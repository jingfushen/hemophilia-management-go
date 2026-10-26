package dicom

import (
	"archive/zip"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

var (
	ErrPathEscape       = errors.New("path escapes upload root")
	ErrSymlink          = errors.New("symlinks are not allowed in upload storage")
	ErrInvalidObject    = errors.New("invalid stored object")
	ErrInvalidExtension = errors.New("unsupported file type")
)

// Storage is the only component that turns an untrusted upload into a file
// in the upload tree. Object names and object directories are always random;
// a caller supplied batch id is never used as a path component.
type Storage struct {
	root string
}

type StoredObject struct {
	// RelativePath is suitable for the database. It never contains an absolute
	// path and always uses slash separators for portability.
	RelativePath string
	Size         int64
	Extension    string
}

// NewStorage validates and creates root. A symlink supplied as the root is
// rejected because resolving it would make the configured containment
// boundary ambiguous.
func NewStorage(root string) (*Storage, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		return nil, fmt.Errorf("upload root is empty")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve upload root: %w", err)
	}
	if info, err := os.Lstat(abs); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, ErrSymlink
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("upload root is not a directory")
		}
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("inspect upload root: %w", err)
	} else if err := os.MkdirAll(abs, 0700); err != nil {
		return nil, fmt.Errorf("create upload root: %w", err)
	}
	return &Storage{root: abs}, nil
}

func (s *Storage) Root() string {
	if s == nil {
		return ""
	}
	return s.root
}

// SafePath joins parts beneath root and verifies lexical containment plus
// every existing path component. Existing symlinks are rejected, including a
// symlink at the final file, so callers cannot read or delete outside root.
func SafePath(root string, parts ...string) (string, error) {
	if strings.TrimSpace(root) == "" {
		return "", ErrPathEscape
	}
	base, err := filepath.Abs(root)
	if err != nil {
		return "", ErrPathEscape
	}
	if info, err := os.Lstat(base); err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return "", ErrSymlink
		}
	} else if !os.IsNotExist(err) {
		return "", ErrPathEscape
	}

	target := base
	for _, part := range parts {
		if err := validateRelativePart(part); err != nil {
			return "", err
		}
		if part == "" {
			continue
		}
		// Convert both separators before joining. This matters on Unix when a
		// Windows-formatted input is tested or arrives from a browser.
		part = strings.ReplaceAll(part, "\\", string(filepath.Separator))
		part = strings.ReplaceAll(part, "/", string(filepath.Separator))
		target = filepath.Join(target, part)
	}
	target = filepath.Clean(target)
	rel, err := filepath.Rel(base, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", ErrPathEscape
	}
	if err := rejectSymlinkComponents(base, rel); err != nil {
		return "", err
	}
	return target, nil
}

func validateRelativePart(part string) error {
	if strings.IndexByte(part, 0) >= 0 {
		return ErrPathEscape
	}
	if part == "" {
		return nil
	}
	if filepath.IsAbs(part) || filepath.VolumeName(part) != "" || strings.HasPrefix(part, "/") || strings.HasPrefix(part, "\\") {
		return ErrPathEscape
	}
	// A colon is not a valid object path character and prevents drive-like
	// forms from being interpreted differently across operating systems.
	if strings.ContainsRune(part, ':') {
		return ErrPathEscape
	}
	for _, component := range strings.FieldsFunc(part, func(r rune) bool { return r == '/' || r == '\\' }) {
		if component == ".." || component == "." {
			return ErrPathEscape
		}
	}
	return nil
}

func rejectSymlinkComponents(base, rel string) error {
	cur := base
	if info, err := os.Lstat(cur); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return ErrSymlink
	}
	if rel == "." {
		return nil
	}
	for _, component := range strings.Split(rel, string(filepath.Separator)) {
		cur = filepath.Join(cur, component)
		info, err := os.Lstat(cur)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return fmt.Errorf("inspect storage path: %w", err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return ErrSymlink
		}
	}
	return nil
}

// Save stores one object under a random patient/object directory. It first
// writes to a staging file and then copies into an O_EXCL destination; this
// gives database-failure cleanup a precise single-file target and prevents a
// pre-created symlink from being followed.
func (s *Storage) Save(reader io.Reader, patientID int64, extension string, maxBytes int64) (StoredObject, error) {
	if s == nil || s.root == "" {
		return StoredObject{}, fmt.Errorf("storage is not configured")
	}
	if reader == nil || patientID <= 0 {
		return StoredObject{}, ErrInvalidObject
	}
	extension, err := normalizeExtension(extension)
	if err != nil {
		return StoredObject{}, err
	}
	if maxBytes <= 0 {
		return StoredObject{}, fmt.Errorf("upload limit must be positive")
	}

	stagingDir, err := SafePath(s.root, ".staging")
	if err != nil {
		return StoredObject{}, err
	}
	if err := os.MkdirAll(stagingDir, 0700); err != nil {
		return StoredObject{}, fmt.Errorf("create staging directory: %w", err)
	}
	if err := rejectSymlinkComponents(s.root, ".staging"); err != nil {
		return StoredObject{}, err
	}
	stage, err := os.CreateTemp(stagingDir, ".upload-*")
	if err != nil {
		return StoredObject{}, fmt.Errorf("create staging file: %w", err)
	}
	stagePath := stage.Name()
	defer os.Remove(stagePath)

	n, copyErr := io.Copy(stage, io.LimitReader(reader, maxBytes+1))
	if closeErr := stage.Close(); copyErr == nil {
		copyErr = closeErr
	}
	if copyErr != nil {
		return StoredObject{}, fmt.Errorf("write upload: %w", copyErr)
	}
	if n <= 0 {
		return StoredObject{}, ErrInvalidObject
	}
	if n > maxBytes {
		return StoredObject{}, fmt.Errorf("upload exceeds configured limit")
	}
	if err := validateObjectMagic(stagePath, extension); err != nil {
		return StoredObject{}, err
	}

	patientDirName := fmt.Sprintf("patient_%d", patientID)
	objectDirName, err := randomToken(16)
	if err != nil {
		return StoredObject{}, err
	}
	objectName, err := randomToken(24)
	if err != nil {
		return StoredObject{}, err
	}
	patientDir, err := SafePath(s.root, patientDirName)
	if err != nil {
		return StoredObject{}, err
	}
	if err := os.MkdirAll(patientDir, 0700); err != nil {
		return StoredObject{}, fmt.Errorf("create patient storage: %w", err)
	}
	if err := rejectSymlinkComponents(s.root, patientDirName); err != nil {
		return StoredObject{}, err
	}
	objectDir, err := SafePath(s.root, patientDirName, objectDirName)
	if err != nil {
		return StoredObject{}, err
	}
	if err := os.Mkdir(objectDir, 0700); err != nil {
		return StoredObject{}, fmt.Errorf("create object storage: %w", err)
	}
	relative := filepath.ToSlash(filepath.Join(patientDirName, objectDirName, objectName+extension))
	finalPath, err := SafePath(s.root, filepath.FromSlash(relative))
	if err != nil {
		return StoredObject{}, err
	}
	final, err := os.OpenFile(finalPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return StoredObject{}, fmt.Errorf("create object: %w", err)
	}
	if err := copyFile(final, stagePath); err != nil {
		_ = final.Close()
		_ = os.Remove(finalPath)
		return StoredObject{}, err
	}
	if err := final.Close(); err != nil {
		_ = os.Remove(finalPath)
		return StoredObject{}, fmt.Errorf("close object: %w", err)
	}
	return StoredObject{RelativePath: relative, Size: n, Extension: extension}, nil
}

func copyFile(dst *os.File, srcPath string) error {
	src, err := os.Open(srcPath)
	if err != nil {
		return fmt.Errorf("open staged upload: %w", err)
	}
	defer src.Close()
	if _, err := io.Copy(dst, src); err != nil {
		return fmt.Errorf("copy staged upload: %w", err)
	}
	return nil
}

func (s *Storage) Resolve(relative string) (string, error) {
	if s == nil || s.root == "" {
		return "", fmt.Errorf("storage is not configured")
	}
	path, err := SafePath(s.root, filepath.FromSlash(relative))
	if err != nil {
		return "", err
	}
	info, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", os.ErrNotExist
		}
		return "", err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return "", ErrSymlink
	}
	if !info.Mode().IsRegular() {
		return "", ErrInvalidObject
	}
	return path, nil
}

// Remove removes one regular object after the same containment and symlink
// checks used for reads. It deliberately does not recursively remove any
// directory; soft deletion therefore cannot be turned into a tree wipe.
func (s *Storage) Remove(relative string) error {
	path, err := s.Resolve(relative)
	if err != nil {
		return err
	}
	if err := os.Remove(path); err != nil {
		return err
	}
	return nil
}

func normalizeExtension(extension string) (string, error) {
	extension = strings.ToLower(strings.TrimSpace(extension))
	if extension == "" {
		return ".dcm", nil
	}
	if !strings.HasPrefix(extension, ".") {
		extension = "." + extension
	}
	switch extension {
	case ".dcm", ".dicom":
		return extension, nil
	case ".zip":
		return extension, nil
	default:
		return "", ErrInvalidExtension
	}
}

func randomToken(bytes int) (string, error) {
	if bytes <= 0 {
		return "", ErrInvalidObject
	}
	b := make([]byte, bytes)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("generate object name: %w", err)
	}
	return hex.EncodeToString(b), nil
}

func validateObjectMagic(path, extension string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	if extension == ".zip" {
		info, err := f.Stat()
		if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 {
			return ErrInvalidObject
		}
		// OpenReader parses the end-of-central-directory record and every
		// central-directory entry without opening or decompressing an entry.
		// This rejects a bare local-file signature and truncated/corrupt ZIPs
		// while keeping the existing maxBytes cap on the staged input.
		if _, err := zip.NewReader(f, info.Size()); err != nil {
			return ErrInvalidObject
		}
		return nil
	}
	var magic [4]byte
	if _, err := f.ReadAt(magic[:], 128); err != nil {
		return ErrInvalidObject
	}
	if string(magic[:]) != "DICM" {
		return ErrInvalidObject
	}
	return nil
}
