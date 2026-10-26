package dicom

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"hemophilia-go/internal/auth"
	"hemophilia-go/internal/httpx"
)

const (
	maxFilesPerUpload = 100
	maxPageSize       = 100
	maxOptimizedSize  = 50
	maxRowsPerQuery   = 1001
	maxFormOverhead   = 16 << 20

	// defaultUploadTimeout mirrors config.defaultUploadTimeout when Register is
	// called without one (for example by an embedder or a test).
	defaultUploadTimeout = 5 * time.Minute
)

type server struct {
	db      *sql.DB
	tokens  *auth.TokenManager
	storage *Storage
	limit   int64
	timeout time.Duration
}

// Register installs both the canonical Go routes and the paths used by the
// original PHP pages. The upload root is intentionally not registered as a
// static directory; every object read goes through authenticated handlers.
//
// uploadTimeout bounds upload processing (multipart parsing, per-file saves and
// the metadata transaction). Values <= 0 fall back to the platform default.
func Register(mux *http.ServeMux, db *sql.DB, tokens *auth.TokenManager, uploadRoot string, maxUpload int64, uploadTimeout time.Duration) {
	if mux == nil {
		return
	}
	st, err := NewStorage(uploadRoot)
	if err != nil {
		// Keep route registration deterministic. Requests receive a generic 500
		// and the initialization error is never sent to clients.
		st = nil
	}
	if uploadTimeout <= 0 {
		uploadTimeout = defaultUploadTimeout
	}
	s := &server{db: db, tokens: tokens, storage: st, limit: maxUpload, timeout: uploadTimeout}

	register := func(paths []string, method string, h http.HandlerFunc) {
		seen := make(map[string]struct{}, len(paths))
		for _, path := range paths {
			if path == "" {
				continue
			}
			if _, ok := seen[path]; ok {
				continue
			}
			seen[path] = struct{}{}
			mux.Handle(path, legacyMethods(method, h))
		}
	}

	register([]string{"/api/upload_dicom.php", "/患者留言/api/upload_dicom.php", "/upload_dicom.php"}, http.MethodPost, s.upload)
	register([]string{"/api/get_patient_dicom.php", "/患者留言/api/get_patient_dicom.php", "/get_patient_dicom.php", "/api/dicom"}, http.MethodGet, s.list)
	register([]string{"/api/delete_dicom.php", "/患者留言/api/delete_dicom.php", "/delete_dicom.php"}, http.MethodPost, s.deleteBatch)
	register([]string{"/api/dicom-download.php", "/dicom-download.php"}, http.MethodGet, s.download)
	register([]string{"/api/dicom-preview.php", "/dicom-preview.php"}, http.MethodGet, s.preview)
	register([]string{
		"/api/dicom-optimized.php",
		"/api/dicom_optimized.php",
		"/患者留言/api/dicom-optimized.php",
		"/dicom-optimized.php",
		"/dicom_optimized.php",
	}, http.MethodGet, s.optimized)
}

func legacyMethods(method string, next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Method == http.MethodOptions {
			w.Header().Set("Allow", method+", OPTIONS")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if !httpx.RequireMethod(w, r, method) {
			return
		}
		next.ServeHTTP(w, r)
	})
}

type apiError struct {
	status  int
	message string
}

func (e apiError) Error() string { return e.message }

func respond(w http.ResponseWriter, status int, success bool, message string, data any) {
	httpx.JSON(w, status, success, message, data)
}

func fail(w http.ResponseWriter, status int, message string) {
	respond(w, status, false, message, nil)
}

func (s *server) authenticate(w http.ResponseWriter, r *http.Request) (auth.Principal, bool) {
	if s == nil || s.tokens == nil {
		fail(w, http.StatusUnauthorized, "未授权")
		return auth.Principal{}, false
	}
	p, err := s.tokens.Authenticate(r)
	if err != nil || p.UserID <= 0 {
		fail(w, http.StatusUnauthorized, "未授权")
		return auth.Principal{}, false
	}
	return p, true
}

func authorizePatient(w http.ResponseWriter, p auth.Principal, patientID int64) bool {
	if patientID <= 0 {
		fail(w, http.StatusBadRequest, "患者ID不能为空")
		return false
	}
	if !isPatientPrincipal(p) {
		fail(w, http.StatusForbidden, "无权访问该患者影像")
		return false
	}
	if p.UserID != patientID {
		fail(w, http.StatusForbidden, "无权访问该患者影像")
		return false
	}
	return true
}

func isPatientPrincipal(p auth.Principal) bool {
	return p.UserID > 0 && strings.EqualFold(strings.TrimSpace(p.Role), "patient")
}

func parsePatientValue(raw string, principal auth.Principal) (int64, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return principal.UserID, nil
	}
	value, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || value <= 0 {
		return 0, fmt.Errorf("invalid patient id")
	}
	return value, nil
}

func rawPatientID(raw json.RawMessage, principal auth.Principal, query string) (int64, error) {
	if len(raw) == 0 || string(raw) == "null" || string(raw) == `""` {
		return parsePatientValue(query, principal)
	}
	var number int64
	if err := json.Unmarshal(raw, &number); err == nil {
		if number <= 0 {
			return 0, errors.New("invalid patient id")
		}
		return number, nil
	}
	var text string
	if err := json.Unmarshal(raw, &text); err != nil {
		return 0, errors.New("invalid patient id")
	}
	return parsePatientValue(text, principal)
}

func (s *server) upload(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r)
	if !ok {
		return
	}
	if s.storage == nil || s.db == nil || s.limit <= 0 {
		fail(w, http.StatusInternalServerError, "服务暂不可用")
		return
	}
	// UPLOAD_TIMEOUT covers the read/save/transaction work below. The outer
	// HTTP read timeout is kept at least as long as this value by cmd/server,
	// so a large but legitimate upload is not cut short by the ordinary API
	// timeout.
	ctx := r.Context()
	if s.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, s.timeout)
		defer cancel()
	}
	if err := parseMultipartWithinLimit(w, r, s.limit); err != nil {
		if errors.Is(err, errRequestTooLarge) {
			fail(w, http.StatusRequestEntityTooLarge, "上传文件过大")
		} else {
			fail(w, http.StatusBadRequest, "上传请求格式不正确")
		}
		return
	}
	if r.MultipartForm == nil {
		fail(w, http.StatusBadRequest, "请选择要上传的文件")
		return
	}
	defer r.MultipartForm.RemoveAll()
	if err := ctx.Err(); err != nil {
		fail(w, http.StatusRequestTimeout, "上传处理超时，请重试")
		return
	}

	patientID, err := parsePatientValue(firstFormValue(r, "patient_id"), p)
	if err != nil || !authorizePatient(w, p, patientID) {
		if err != nil {
			fail(w, http.StatusBadRequest, "患者ID不能为空")
		}
		return
	}
	files := r.MultipartForm.File["files[]"]
	if len(files) == 0 {
		files = r.MultipartForm.File["files"]
	}
	if len(files) == 0 {
		fail(w, http.StatusBadRequest, "请选择要上传的文件")
		return
	}
	if len(files) > maxFilesPerUpload {
		fail(w, http.StatusRequestEntityTooLarge, "一次上传的文件数量过多")
		return
	}

	batchID := firstFormValue(r, "batch_id")
	if batchID == "" {
		batchID, err = newBatchID()
	} else {
		err = validateBatchID(batchID)
	}
	if err != nil {
		fail(w, http.StatusBadRequest, "批次ID格式不正确")
		return
	}
	folderName := strings.TrimSpace(firstFormValue(r, "folder_name"))
	notes := strings.TrimSpace(firstFormValue(r, "notes"))
	if !validMetadata(folderName, 255) || !validMetadata(notes, 4096) {
		fail(w, http.StatusBadRequest, "备注或文件夹名称过长")
		return
	}

	objects := make([]StoredObject, 0, len(files))
	cleanup := func() {
		for _, object := range objects {
			_ = s.storage.Remove(object.RelativePath)
		}
	}
	var totalSize int64
	for _, header := range files {
		if err := ctx.Err(); err != nil {
			cleanup()
			fail(w, http.StatusRequestTimeout, "上传处理超时，请重试")
			return
		}
		if header == nil || header.Size < 1 {
			cleanup()
			fail(w, http.StatusBadRequest, "文件不能为空")
			return
		}
		name := safeOriginalName(header.Filename)
		if name == "" {
			cleanup()
			fail(w, http.StatusBadRequest, "文件名不正确")
			return
		}
		ext, fileType, ok := uploadExtension(name)
		if !ok {
			cleanup()
			fail(w, http.StatusUnsupportedMediaType, "仅支持DICOM或ZIP文件")
			return
		}
		if totalSize >= s.limit || header.Size > s.limit-totalSize {
			cleanup()
			fail(w, http.StatusRequestEntityTooLarge, "上传文件过大")
			return
		}
		input, openErr := header.Open()
		if openErr != nil {
			cleanup()
			fail(w, http.StatusBadRequest, "读取上传文件失败")
			return
		}
		object, saveErr := s.storage.Save(input, patientID, ext, s.limit-totalSize)
		_ = input.Close()
		if saveErr != nil {
			cleanup()
			if errors.Is(saveErr, ErrInvalidObject) {
				fail(w, http.StatusUnsupportedMediaType, "文件内容不是有效的DICOM或ZIP")
			} else {
				fail(w, http.StatusBadRequest, "保存上传文件失败")
			}
			return
		}
		objects = append(objects, object)
		totalSize += object.Size
		_ = fileType // stored below alongside the header metadata
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		cleanup()
		fail(w, http.StatusInternalServerError, "上传失败，请稍后重试")
		return
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback()
			cleanup()
		}
	}()
	for i, header := range files {
		name := safeOriginalName(header.Filename)
		_, fileType, _ := uploadExtension(name)
		if _, err = tx.ExecContext(ctx, `INSERT INTO patient_dicom_images
            (patient_id, folder_name, file_name, file_path, file_size, file_type, upload_batch_id, status, notes)
            VALUES (?, ?, ?, ?, ?, ?, ?, 'active', ?)`,
			patientID, nullable(folderName), name, objects[i].RelativePath, objects[i].Size, fileType, batchID, nullable(notes)); err != nil {
			fail(w, http.StatusInternalServerError, "上传失败，请稍后重试")
			return
		}
	}
	if err = tx.Commit(); err != nil {
		fail(w, http.StatusInternalServerError, "上传失败，请稍后重试")
		return
	}
	committed = true

	resultFiles := make([]map[string]any, 0, len(files))
	for i, header := range files {
		name := safeOriginalName(header.Filename)
		_, fileType, _ := uploadExtension(name)
		resultFiles = append(resultFiles, map[string]any{
			"name": name, "size": objects[i].Size, "type": fileType,
		})
	}
	respond(w, http.StatusOK, true, "上传成功", map[string]any{
		"batch_id":        batchID,
		"upload_batch_id": batchID,
		"uploaded_count":  len(objects),
		"total_size":      totalSize,
		"files":           resultFiles,
	})
}

var errRequestTooLarge = errors.New("multipart request too large")

func parseMultipartWithinLimit(w http.ResponseWriter, r *http.Request, maxBytes int64) error {
	if r == nil || r.Body == nil || maxBytes <= 0 {
		return errors.New("invalid multipart request")
	}
	requestLimit := maxBytes + maxFormOverhead
	if requestLimit < maxBytes {
		requestLimit = maxBytes
	}
	r.Body = http.MaxBytesReader(w, r.Body, requestLimit)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return errRequestTooLarge
		}
		return err
	}
	return nil
}

func firstFormValue(r *http.Request, key string) string {
	if r == nil || r.MultipartForm == nil {
		return ""
	}
	values := r.MultipartForm.Value[key]
	if len(values) == 0 {
		return ""
	}
	return strings.TrimSpace(values[0])
}

func validMetadata(value string, max int) bool {
	return utf8.ValidString(value) && len(value) <= max && !strings.ContainsRune(value, 0)
}

func nullable(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func safeOriginalName(name string) string {
	name = strings.TrimSpace(strings.ReplaceAll(name, "\\", "/"))
	name = filepath.Base(name)
	if name == "." || name == ".." || strings.ContainsAny(name, "\r\n\x00") || !utf8.ValidString(name) {
		return ""
	}
	if len(name) > 255 {
		name = name[:255]
		for !utf8.ValidString(name) {
			name = name[:len(name)-1]
		}
	}
	return name
}

func uploadExtension(name string) (extension, fileType string, ok bool) {
	extension = strings.ToLower(filepath.Ext(name))
	switch extension {
	case ".zip":
		return extension, "zip", true
	case ".dcm", ".dicom":
		return extension, "dicom", true
	case "":
		return ".dcm", "dicom", true
	default:
		return "", "", false
	}
}

func validateBatchID(value string) error {
	if value == "" || len(value) > 64 {
		return ErrInvalidObject
	}
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			continue
		}
		return ErrInvalidObject
	}
	return nil
}

func newBatchID() (string, error) {
	token, err := randomToken(16)
	if err != nil {
		return "", err
	}
	return "batch-" + token, nil
}

type fileRecord struct {
	ID                int64
	PatientID         int64
	BatchID           string
	FolderName        string
	FileName          string
	FilePath          string
	FileSize          int64
	FileType          string
	Modality          string
	PatientName       string
	StudyDate         string
	StudyDescription  string
	SeriesDescription string
	InstitutionName   string
	Notes             string
	CreatedAt         string
}

func (s *server) list(w http.ResponseWriter, r *http.Request) {
	s.listWithOptions(w, r, false)
}

func (s *server) optimized(w http.ResponseWriter, r *http.Request) {
	s.listWithOptions(w, r, true)
}

func (s *server) listWithOptions(w http.ResponseWriter, r *http.Request, optimized bool) {
	p, ok := s.authenticate(w, r)
	if !ok {
		return
	}
	if s.db == nil {
		fail(w, http.StatusInternalServerError, "服务暂不可用")
		return
	}
	patientID, err := parsePatientValue(r.URL.Query().Get("patient_id"), p)
	if err != nil {
		fail(w, http.StatusBadRequest, "患者ID不能为空")
		return
	}
	if !authorizePatient(w, p, patientID) {
		return
	}
	batchID := strings.TrimSpace(r.URL.Query().Get("batch_id"))
	if batchID == "" {
		batchID = strings.TrimSpace(r.URL.Query().Get("upload_batch_id"))
	}
	if batchID != "" {
		if err := validateBatchID(batchID); err != nil {
			fail(w, http.StatusBadRequest, "批次ID格式不正确")
			return
		}
	}
	page, limit := parsePage(r, optimized)
	rows, err := s.queryRecords(r.Context(), patientID, batchID)
	if err != nil {
		fail(w, http.StatusInternalServerError, "获取失败，请稍后重试")
		return
	}
	if batchID != "" {
		files := make([]map[string]any, 0, len(rows))
		for _, row := range rows {
			files = append(files, s.fileJSON(row, true))
		}
		respond(w, http.StatusOK, true, "获取成功", map[string]any{
			"batch_id": batchID, "upload_batch_id": batchID,
			"files": files, "total": len(files),
		})
		return
	}
	previewOnly := optimized && parseTruthy(r.URL.Query().Get("preview"))
	result := groupBatches(rows, page, limit, optimized, previewOnly)
	respond(w, http.StatusOK, true, "获取成功", result)
}

func parseTruthy(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func parsePage(r *http.Request, optimized bool) (int, int) {
	page, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("page")))
	if page < 1 {
		page = 1
	}
	limit, _ := strconv.Atoi(strings.TrimSpace(r.URL.Query().Get("limit")))
	max := maxPageSize
	if optimized {
		max = maxOptimizedSize
	}
	if limit < 1 {
		limit = 20
	}
	if limit > max {
		limit = max
	}
	return page, limit
}

func (s *server) queryRecords(ctx context.Context, patientID int64, batchID string) ([]fileRecord, error) {
	query := `SELECT id, patient_id, upload_batch_id, folder_name, file_name, file_path,
        file_size, file_type, modality, patient_name_dicom, study_date,
        study_description, series_description, institution_name, notes, created_at
        FROM patient_dicom_images WHERE patient_id = ? AND status = 'active'`
	args := []any{patientID}
	if batchID != "" {
		query += " AND upload_batch_id = ?"
		args = append(args, batchID)
	}
	query += " ORDER BY created_at DESC, file_name ASC LIMIT " + strconv.Itoa(maxRowsPerQuery)
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]fileRecord, 0)
	for rows.Next() {
		var row fileRecord
		var folder, name, path, typ, modality, patientName, studyDate, studyDesc, seriesDesc, institution, notes, created sql.NullString
		var size sql.NullInt64
		if err := rows.Scan(&row.ID, &row.PatientID, &row.BatchID, &folder, &name, &path, &size, &typ, &modality, &patientName, &studyDate, &studyDesc, &seriesDesc, &institution, &notes, &created); err != nil {
			return nil, err
		}
		row.FolderName, row.FileName, row.FilePath = folder.String, safeOriginalName(name.String), path.String
		row.FileSize, row.FileType, row.Modality = size.Int64, typ.String, modality.String
		row.PatientName, row.StudyDate, row.StudyDescription = patientName.String, studyDate.String, studyDesc.String
		row.SeriesDescription, row.InstitutionName, row.Notes, row.CreatedAt = seriesDesc.String, institution.String, notes.String, created.String
		result = append(result, row)
	}
	return result, rows.Err()
}

func groupBatches(rows []fileRecord, page, limit int, optimized, previewOnly bool) map[string]any {
	type grouped struct {
		id    string
		files []fileRecord
	}
	groups := make([]grouped, 0)
	index := make(map[string]int)
	for _, row := range rows {
		key := row.BatchID + "\x00" + row.FolderName
		pos, ok := index[key]
		if !ok {
			index[key] = len(groups)
			groups = append(groups, grouped{id: row.BatchID, files: []fileRecord{row}})
		} else {
			groups[pos].files = append(groups[pos].files, row)
		}
	}
	start := (page - 1) * limit
	if start < 0 || start >= len(groups) {
		start = len(groups)
	}
	end := start + limit
	if end > len(groups) {
		end = len(groups)
	}
	batches := make([]map[string]any, 0, end-start)
	for _, group := range groups[start:end] {
		files := group.files
		previewCount := 3
		if previewOnly {
			previewCount = 1
		}
		if len(files) > previewCount {
			files = files[:previewCount]
		}
		var totalSize int64
		for _, row := range group.files {
			totalSize += row.FileSize
		}
		previewFiles := make([]map[string]any, 0, len(files))
		for _, row := range files {
			previewFiles = append(previewFiles, sFileJSON(row, optimized, true))
		}
		batch := map[string]any{
			"upload_batch_id":      group.id,
			"batch_id":             group.id,
			"folder_name":          group.files[0].FolderName,
			"file_count":           len(group.files),
			"total_size":           totalSize,
			"total_size_formatted": formatSize(totalSize),
			"modality":             group.files[0].Modality,
			"study_date":           group.files[0].StudyDate,
			"study_description":    group.files[0].StudyDescription,
			"institution_name":     group.files[0].InstitutionName,
			"notes":                group.files[0].Notes,
			"upload_time":          group.files[0].CreatedAt,
			"last_upload_time":     group.files[len(group.files)-1].CreatedAt,
			"preview_files":        previewFiles,
		}
		if optimized {
			batch["load_strategy"] = loadStrategy(totalSize, len(group.files))
		}
		batches = append(batches, batch)
	}
	return map[string]any{
		"batches": batches, "total": len(groups), "page": page, "limit": limit,
		"total_pages": (len(groups) + limit - 1) / limit,
	}
}

func (s *server) fileJSON(row fileRecord, withDownload bool) map[string]any {
	return sFileJSON(row, false, withDownload)
}

func sFileJSON(row fileRecord, optimized bool, withDownload ...bool) map[string]any {
	id := strconv.FormatInt(row.ID, 10)
	file := map[string]any{
		"id": row.ID, "file_name": row.FileName, "file_size": row.FileSize,
		"file_size_formatted": formatSize(row.FileSize), "file_type": row.FileType,
		"modality": row.Modality, "patient_name_dicom": row.PatientName, "study_date": row.StudyDate,
		"study_description": row.StudyDescription, "series_description": row.SeriesDescription,
		"institution_name": row.InstitutionName, "folder_name": row.FolderName,
		"created_at": row.CreatedAt,
		// file_url is a controlled endpoint, never a path under uploadRoot.
		"file_url": "/api/dicom-download.php?id=" + id + "&batch=" + url.QueryEscape(row.BatchID),
	}
	if len(withDownload) == 0 || withDownload[0] || optimized {
		file["download_url"] = file["file_url"]
	}
	if optimized {
		file["preview_url"] = "/api/dicom-preview.php?id=" + id
	}
	return file
}

func formatSize(size int64) string {
	if size >= 1<<30 {
		return fmt.Sprintf("%.2f GB", float64(size)/(1<<30))
	}
	if size >= 1<<20 {
		return fmt.Sprintf("%.2f MB", float64(size)/(1<<20))
	}
	if size >= 1<<10 {
		return fmt.Sprintf("%.2f KB", float64(size)/(1<<10))
	}
	return strconv.FormatInt(size, 10) + " B"
}

func loadStrategy(size int64, count int) map[string]any {
	if size > 100<<20 {
		return map[string]any{"strategy": "chunked", "description": "文件较大，建议分块加载", "recommend_preview": true, "batch_size": 5}
	}
	if count > 50 {
		return map[string]any{"strategy": "lazy", "description": "文件数量多，建议懒加载", "recommend_preview": true, "batch_size": 10}
	}
	return map[string]any{"strategy": "direct", "description": "文件较小，可直接加载", "recommend_preview": false, "batch_size": count}
}

func (s *server) deleteBatch(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r)
	if !ok {
		return
	}
	if s.db == nil {
		fail(w, http.StatusInternalServerError, "服务暂不可用")
		return
	}
	var body struct {
		PatientID    json.RawMessage `json:"patient_id"`
		BatchID      string          `json:"batch_id"`
		DicomBatchID string          `json:"dicom_batch_id"`
	}
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type"))), "application/json") {
		if err := httpx.DecodeJSON(w, r, &body, 1<<20); err != nil {
			// JSON decoder may have already written a compatible error response.
			return
		}
	} else {
		// ParseForm historically accepted a much larger body than the JSON
		// decoder. Keep the compatibility form endpoint on the same bounded
		// request budget so an authenticated caller cannot force an unbounded
		// form allocation before validation reaches the database.
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		if err := r.ParseForm(); err != nil {
			var maxErr *http.MaxBytesError
			if errors.As(err, &maxErr) {
				fail(w, http.StatusRequestEntityTooLarge, "请求数据过大")
				return
			}
			fail(w, http.StatusBadRequest, "请求格式不正确")
			return
		}
		body.PatientID = json.RawMessage(strconv.Quote(strings.TrimSpace(r.FormValue("patient_id"))))
		body.BatchID = strings.TrimSpace(r.FormValue("batch_id"))
		body.DicomBatchID = strings.TrimSpace(r.FormValue("dicom_batch_id"))
	}
	patientID, patientErr := rawPatientID(body.PatientID, p, r.URL.Query().Get("patient_id"))
	if patientErr != nil {
		fail(w, http.StatusBadRequest, "患者ID不能为空")
		return
	}
	if !authorizePatient(w, p, patientID) {
		return
	}
	batchID := strings.TrimSpace(body.DicomBatchID)
	if batchID == "" {
		batchID = strings.TrimSpace(body.BatchID)
	}
	if batchID == "" {
		batchID = strings.TrimSpace(r.URL.Query().Get("batch_id"))
	}
	if err := validateBatchID(batchID); err != nil {
		fail(w, http.StatusBadRequest, "DICOM批次ID不能为空或格式不正确")
		return
	}
	result, err := s.db.ExecContext(r.Context(), `UPDATE patient_dicom_images SET status = 'deleted'
        WHERE patient_id = ? AND upload_batch_id = ? AND status = 'active'`, patientID, batchID)
	if err != nil {
		fail(w, http.StatusInternalServerError, "删除失败，请稍后重试")
		return
	}
	count, err := result.RowsAffected()
	if err != nil {
		fail(w, http.StatusInternalServerError, "删除失败，请稍后重试")
		return
	}
	alreadyDeleted := false
	if count == 0 {
		// A repeated request is idempotent, but the existence check must retain
		// the patient predicate so one patient cannot probe another patient's
		// batch identifiers. The status check is deliberately metadata-only:
		// physical purge is a separate retention workflow and is not performed
		// by this request.
		var marker int
		err := s.db.QueryRowContext(r.Context(), `SELECT 1
            FROM patient_dicom_images
            WHERE patient_id = ? AND upload_batch_id = ? AND status = 'deleted'
            LIMIT 1`, patientID, batchID).Scan(&marker)
		if errors.Is(err, sql.ErrNoRows) {
			fail(w, http.StatusNotFound, "影像记录不存在")
			return
		}
		if err != nil {
			fail(w, http.StatusInternalServerError, "删除失败，请稍后重试")
			return
		}
		alreadyDeleted = true
	}
	respond(w, http.StatusOK, true, "影像已隐藏/按留存策略保留", map[string]any{
		"batch_id":        batchID,
		"deleted_count":   count,
		"deletion_mode":   "soft",
		"purge_status":    "retained",
		"already_deleted": alreadyDeleted,
	})
}

func parseID(raw string) (int64, error) {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0, errors.New("invalid id")
	}
	return id, nil
}

func (s *server) loadRecord(ctx context.Context, p auth.Principal, id int64, batchID string) (fileRecord, error) {
	if batchID != "" {
		if err := validateBatchID(batchID); err != nil {
			return fileRecord{}, apiError{http.StatusBadRequest, "批次ID格式不正确"}
		}
	}
	query := `SELECT id, patient_id, upload_batch_id, folder_name, file_name, file_path,
        file_size, file_type, modality, patient_name_dicom, study_date, study_description,
        series_description, institution_name, notes, created_at
        FROM patient_dicom_images WHERE id = ? AND patient_id = ? AND status = 'active'`
	args := []any{id, p.UserID}
	if batchID != "" {
		query += " AND upload_batch_id = ?"
		args = append(args, batchID)
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return fileRecord{}, err
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return fileRecord{}, err
		}
		return fileRecord{}, sql.ErrNoRows
	}
	var row fileRecord
	var folder, name, path, typ, modality, patientName, studyDate, studyDesc, seriesDesc, institution, notes, created sql.NullString
	var size sql.NullInt64
	if err := rows.Scan(&row.ID, &row.PatientID, &row.BatchID, &folder, &name, &path, &size, &typ, &modality, &patientName, &studyDate, &studyDesc, &seriesDesc, &institution, &notes, &created); err != nil {
		return fileRecord{}, err
	}
	row.FolderName, row.FileName, row.FilePath = folder.String, safeOriginalName(name.String), path.String
	row.FileSize, row.FileType, row.Modality = size.Int64, typ.String, modality.String
	row.PatientName, row.StudyDate, row.StudyDescription = patientName.String, studyDate.String, studyDesc.String
	row.SeriesDescription, row.InstitutionName, row.Notes, row.CreatedAt = seriesDesc.String, institution.String, notes.String, created.String
	return row, nil
}

func (s *server) download(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r)
	if !ok {
		return
	}
	if !isPatientPrincipal(p) {
		fail(w, http.StatusForbidden, "无权访问该患者影像")
		return
	}
	id, err := parseID(r.URL.Query().Get("id"))
	if err != nil || s.db == nil || s.storage == nil {
		if err != nil {
			fail(w, http.StatusBadRequest, "文件ID不正确")
		} else {
			fail(w, http.StatusInternalServerError, "服务暂不可用")
		}
		return
	}
	batchID := strings.TrimSpace(r.URL.Query().Get("batch"))
	if batchID == "" {
		batchID = strings.TrimSpace(r.URL.Query().Get("batch_id"))
	}
	row, err := s.loadRecord(r.Context(), p, id, batchID)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, http.StatusNotFound, "文件不存在")
		return
	}
	if err != nil {
		if ae, ok := err.(apiError); ok {
			fail(w, ae.status, ae.message)
		} else {
			fail(w, http.StatusInternalServerError, "获取文件失败")
		}
		return
	}
	path, err := s.storage.Resolve(row.FilePath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			fail(w, http.StatusNotFound, "文件不存在")
		} else {
			fail(w, http.StatusNotFound, "文件不存在")
		}
		return
	}
	f, err := os.Open(path)
	if err != nil {
		fail(w, http.StatusNotFound, "文件不存在")
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		fail(w, http.StatusNotFound, "文件不存在")
		return
	}
	size := info.Size()
	w.Header().Set("Accept-Ranges", "bytes")
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", downloadContentType(row.FileType, row.FileName))
	w.Header().Set("Content-Disposition", contentDisposition(row.FileName))
	if !info.ModTime().IsZero() {
		w.Header().Set("Last-Modified", info.ModTime().UTC().Format(http.TimeFormat))
	}
	rangeHeader := strings.TrimSpace(r.Header.Get("Range"))
	if rangeHeader == "" {
		w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
		w.WriteHeader(http.StatusOK)
		_, _ = io.Copy(w, f)
		return
	}
	byteRange, err := ParseRange(rangeHeader, size)
	if err != nil {
		w.Header().Set("Content-Range", "bytes */"+strconv.FormatInt(size, 10))
		fail(w, http.StatusRequestedRangeNotSatisfiable, "请求的文件范围无效")
		return
	}
	if _, err := f.Seek(byteRange.Start, io.SeekStart); err != nil {
		fail(w, http.StatusInternalServerError, "读取文件失败")
		return
	}
	w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", byteRange.Start, byteRange.End, size))
	w.Header().Set("Content-Length", strconv.FormatInt(byteRange.Length(), 10))
	w.WriteHeader(http.StatusPartialContent)
	_, _ = io.CopyN(w, f, byteRange.Length())
}

func downloadContentType(fileType, name string) string {
	if strings.EqualFold(fileType, "zip") || strings.EqualFold(filepath.Ext(name), ".zip") {
		return "application/zip"
	}
	return "application/dicom"
}

func contentDisposition(name string) string {
	name = safeOriginalName(name)
	if name == "" {
		name = "download.dcm"
	}
	// ASCII fallback plus RFC 5987 UTF-8 name. The fallback is sanitized to
	// ensure neither CR/LF nor quote characters can alter response headers.
	fallback := strings.Map(func(r rune) rune {
		if r < 0x20 || r > 0x7e || r == '"' || r == '\\' {
			return '_'
		}
		return r
	}, name)
	if fallback == "" {
		fallback = "download.dcm"
	}
	return `attachment; filename="` + fallback + `"; filename*=UTF-8''` + url.PathEscape(name)
}

func (s *server) preview(w http.ResponseWriter, r *http.Request) {
	p, ok := s.authenticate(w, r)
	if !ok {
		return
	}
	if !isPatientPrincipal(p) {
		fail(w, http.StatusForbidden, "无权访问该患者影像")
		return
	}
	id, err := parseID(r.URL.Query().Get("id"))
	if err != nil || s.db == nil || s.storage == nil {
		fail(w, http.StatusBadRequest, "文件ID不正确")
		return
	}
	batchID := strings.TrimSpace(r.URL.Query().Get("batch"))
	if batchID == "" {
		batchID = strings.TrimSpace(r.URL.Query().Get("batch_id"))
	}
	row, err := s.loadRecord(r.Context(), p, id, batchID)
	if errors.Is(err, sql.ErrNoRows) {
		fail(w, http.StatusNotFound, "文件不存在")
		return
	}
	if err != nil {
		if ae, ok := err.(apiError); ok {
			fail(w, ae.status, ae.message)
		} else {
			fail(w, http.StatusInternalServerError, "获取文件失败")
		}
		return
	}
	if _, err := s.storage.Resolve(row.FilePath); err != nil {
		fail(w, http.StatusNotFound, "文件不存在")
		return
	}
	preview, err := base64.StdEncoding.DecodeString(onePixelJPEG)
	if err != nil {
		fail(w, http.StatusInternalServerError, "预览生成失败")
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Content-Length", strconv.Itoa(len(preview)))
	w.Header().Set("Cache-Control", "private, max-age=300")
	w.Header().Set("Content-Disposition", `inline; filename="preview.jpg"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(preview)
}

// A tiny valid JPEG is enough for the compatibility preview endpoint. Actual
// DICOM rendering can be added behind the same authenticated contract later.
const onePixelJPEG = "/9j/4AAQSkZJRgABAQAAAQABAAD/2wBDAP//////////////////////////////////////////////////////////////////////////////////////2wBDAf//////////////////////////////////////////////////////////////////////////////////////wAARCAABAAEDASIAAhEBAxEB/8QAFQABAQAAAAAAAAAAAAAAAAAAAAX/xAAUEAEAAAAAAAAAAAAAAAAAAAAA/9oADAMBAAIQAxAAAAF//8QAFBABAAAAAAAAAAAAAAAAAAAAAP/aAAgBAQABBQJ//8QAFBEBAAAAAAAAAAAAAAAAAAAAAP/aAAgBAwEBPwF//8QAFBEBAAAAAAAAAAAAAAAAAAAAAP/aAAgBAgEBPwF//8QAFBABAAAAAAAAAAAAAAAAAAAAAP/aAAgBAQAGPwJ//8QAFBABAAAAAAAAAAAAAAAAAAAAAP/aAAgBAQABPyF//9k="
