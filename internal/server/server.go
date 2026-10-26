// Package server wires the platform HTTP concerns together. Feature packages
// register their routes through Registrar without being imported here, which
// keeps this bootstrap package buildable while the migration is in progress.
package server

import (
	"context"
	"database/sql"
	"log"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"hemophilia-go/internal/config"
	"hemophilia-go/internal/httpx"
)

// Registrar is implemented by a feature package that owns a set of routes.
// Registrars are intentionally independent of this package's Server type.
type Registrar interface {
	RegisterRoutes(mux *http.ServeMux)
}

// RegistrarFunc adapts a function into a Registrar.
type RegistrarFunc func(mux *http.ServeMux)

func (f RegistrarFunc) RegisterRoutes(mux *http.ServeMux) {
	if f != nil {
		f(mux)
	}
}

// RouteRegistrar is a descriptive alias for RegistrarFunc.
type RouteRegistrar = RegistrarFunc

// Options controls construction of a Server. New and NewWithDB are the
// convenient forms for the common cases.
type Options struct {
	DB         *sql.DB
	Registrars []Registrar
	Logger     *log.Logger
}

// Server is an HTTP application and implements http.Handler.
type Server struct {
	Config config.Config
	DB     *sql.DB

	Mux     *http.ServeMux
	Handler http.Handler
	logger  *log.Logger
}

// New creates an application without a database dependency. A database can
// be attached later with NewWithDB, keeping local/static development simple.
func New(cfg config.Config, registrars ...Registrar) *Server {
	return NewWithOptions(cfg, Options{Registrars: registrars})
}

// NewWithDB creates an application whose health endpoint also verifies the
// supplied database connection.
func NewWithDB(cfg config.Config, db *sql.DB, registrars ...Registrar) *Server {
	return NewWithOptions(cfg, Options{DB: db, Registrars: registrars})
}

// NewWithOptions is the extensible constructor used by the command package
// and tests. It does not open a database; database ownership stays with the
// caller.
func NewWithOptions(cfg config.Config, options Options) *Server {
	if strings.TrimSpace(cfg.StaticRoot) == "" {
		cfg.StaticRoot = "."
	}
	if strings.TrimSpace(cfg.UploadRoot) == "" {
		cfg.UploadRoot = "./uploads"
	}
	app := &Server{
		Config: cfg,
		DB:     options.DB,
		Mux:    http.NewServeMux(),
		logger: options.Logger,
	}

	app.Mux.HandleFunc("/healthz", app.health)
	for _, registrar := range options.Registrars {
		if registrar != nil {
			registrar.RegisterRoutes(app.Mux)
		}
	}

	// Feature and health routes are registered before the static catch-all.
	// This allows the original UI to remain available while APIs migrate.
	// Static fallback is deliberately filtered: upload objects and server-side
	// source/configuration files are private and must never be served here.
	app.Mux.Handle("/flutter_web", httpx.Methods(http.MethodGet, http.MethodHead)(http.HandlerFunc(redirectFlutterWeb)))
	app.Mux.Handle("/flutter_web/", httpx.Methods(http.MethodGet, http.MethodHead)(flutterStaticHandler(cfg.StaticRoot, cfg.UploadRoot)))
	staticHandler := strictStaticHandler(cfg.StaticRoot, cfg.UploadRoot)
	app.Mux.Handle("/", httpx.Methods(http.MethodGet, http.MethodHead)(staticHandler))

	// Inspect the URL before ServeMux's canonical-path redirects. This closes
	// the /uploads/../... normalization gap in addition to the static file
	// handler's filesystem containment check below.
	var handler http.Handler = rejectUploadURLPaths(app.Mux)
	handler = SecurityHeaders(handler)
	handler = CORS(cfg)(handler)
	app.Handler = handler
	return app
}

// NewHandler returns the composed handler directly for users that do not
// need access to the Server value.
func NewHandler(cfg config.Config, registrars ...Registrar) http.Handler {
	return New(cfg, registrars...)
}

// Register adds feature registrars to a mux. It is useful when an embedding
// application owns the mux lifecycle itself.
func Register(mux *http.ServeMux, registrars ...Registrar) {
	if mux == nil {
		return
	}
	for _, registrar := range registrars {
		if registrar != nil {
			registrar.RegisterRoutes(mux)
		}
	}
}

// RegisterFuncs adapts plain route-registration functions without requiring
// feature packages to define a type.
func RegisterFuncs(mux *http.ServeMux, registrars ...func(*http.ServeMux)) {
	if mux == nil {
		return
	}
	for _, registrar := range registrars {
		if registrar != nil {
			registrar(mux)
		}
	}
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if s == nil || s.Handler == nil {
		httpx.JSON(w, http.StatusServiceUnavailable, false, "server is not configured", nil)
		return
	}
	s.Handler.ServeHTTP(w, r)
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	if !httpx.RequireMethod(w, r, http.MethodGet, http.MethodHead) {
		return
	}
	data := map[string]string{"status": "ok"}
	status := http.StatusOK
	if s.DB != nil {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		err := s.DB.PingContext(ctx)
		cancel()
		if err != nil {
			status = http.StatusServiceUnavailable
			data["status"] = "degraded"
			data["database"] = "unavailable"
			httpx.JSON(w, status, false, "database is unavailable", data)
			return
		}
		data["database"] = "ok"
	}
	httpx.JSON(w, status, true, "ok", data)
}

// SecurityHeaders applies conservative browser security headers to every
// response, including static assets and API errors.
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := w.Header()
		header.Set("X-Content-Type-Options", "nosniff")
		header.Set("X-Frame-Options", "DENY")
		header.Set("Referrer-Policy", "strict-origin-when-cross-origin")
		header.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		header.Set("Content-Security-Policy", browserContentSecurityPolicy)
		if r != nil && r.TLS != nil {
			header.Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}
		if next == nil {
			httpx.JSON(w, http.StatusServiceUnavailable, false, "handler is not configured", nil)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// browserContentSecurityPolicy covers the resources used by the copied UI
// while keeping every other origin unavailable by default. All third-party
// libraries used by the legacy pages are vendored under assets/vendor and
// 医学影像浏览器/vendor, so no external script/style/font origin is allowed.
// The UI still has inline scripts, inline styles, and inline event handlers,
// so the temporary unsafe-inline allowances are explicit. These should be
// removed as the legacy pages are migrated to external, nonce- or
// hash-authorized assets.
const browserContentSecurityPolicy = "default-src 'self'; object-src 'none'; base-uri 'self'; frame-ancestors 'none'; " +
	"script-src 'self' 'unsafe-inline'; " +
	"script-src-attr 'unsafe-inline'; " +
	"style-src 'self' 'unsafe-inline'; " +
	"style-src-attr 'unsafe-inline'; " +
	"connect-src 'self'; " +
	"img-src 'self' data: blob:; " +
	"font-src 'self'; " +
	"worker-src 'self' blob:; " +
	"form-action 'self'"

// flutterContentSecurityPolicy adds the WebAssembly evaluation permission
// required by Flutter's CanvasKit renderer while retaining the same-origin
// network policy used by the legacy UI. It is deliberately applied only by
// the Flutter handler below; cross-origin isolation headers are not required
// for this build and are not added globally.
const flutterContentSecurityPolicy = "default-src 'self'; object-src 'none'; base-uri 'self'; frame-ancestors 'none'; " +
	"script-src 'self' 'unsafe-inline' 'wasm-unsafe-eval'; " +
	"script-src-attr 'unsafe-inline'; " +
	"style-src 'self' 'unsafe-inline'; " +
	"style-src-attr 'unsafe-inline'; " +
	"connect-src 'self'; " +
	"img-src 'self' data: blob:; " +
	"font-src 'self'; " +
	"worker-src 'self' blob:; " +
	"form-action 'self'"

// CORS returns middleware configured from CORS_ALLOWED_ORIGINS.
func CORS(cfg config.Config) func(http.Handler) http.Handler {
	allowed := append([]string(nil), cfg.CORSAllowedOrigins...)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r == nil {
				if next != nil {
					next.ServeHTTP(w, r)
				}
				return
			}
			origin := strings.TrimSpace(r.Header.Get("Origin"))
			if origin == "" {
				if next == nil {
					httpx.JSON(w, http.StatusServiceUnavailable, false, "handler is not configured", nil)
					return
				}
				next.ServeHTTP(w, r)
				return
			}

			matched, wildcard := originAllowed(origin, allowed)
			if !wildcard {
				w.Header().Add("Vary", "Origin")
			}
			if matched {
				if wildcard {
					w.Header().Set("Access-Control-Allow-Origin", "*")
				} else {
					w.Header().Set("Access-Control-Allow-Origin", origin)
				}
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Requested-With")
				w.Header().Set("Access-Control-Expose-Headers", "Content-Length, X-Request-ID")
				w.Header().Set("Access-Control-Max-Age", "600")
			}

			if r.Method == http.MethodOptions {
				w.Header().Add("Vary", "Access-Control-Request-Method")
				w.Header().Add("Vary", "Access-Control-Request-Headers")
				if !matched {
					httpx.JSON(w, http.StatusForbidden, false, "origin is not allowed", nil)
					return
				}
				w.WriteHeader(http.StatusNoContent)
				return
			}
			if next == nil {
				httpx.JSON(w, http.StatusServiceUnavailable, false, "handler is not configured", nil)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// CORSWithOrigins is a convenience for tests and embedders that do not have
// a complete Config value available.
func CORSWithOrigins(origins []string) func(http.Handler) http.Handler {
	return CORS(config.Config{CORSAllowedOrigins: origins})
}

func originAllowed(origin string, allowed []string) (matched, wildcard bool) {
	for _, candidate := range allowed {
		candidate = strings.TrimSpace(candidate)
		if candidate == "*" {
			return true, true
		}
		if candidate != "" && strings.EqualFold(candidate, origin) {
			return true, false
		}
	}
	return false, false
}

func rejectUploadURLPaths(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r != nil {
			rawPath := r.URL.Path
			if rawPath == "/uploads" || strings.HasPrefix(rawPath, "/uploads/") {
				http.NotFound(w, r)
				return
			}
			// ServeMux canonicalizes paths containing dot segments before it
			// dispatches to a pattern. Reject malformed Flutter paths here so
			// /flutter_web/../index.html cannot be redirected into the legacy
			// root handler.
			if strings.HasPrefix(rawPath, "/flutter_web/") && !safeFlutterURLPath(rawPath) {
				http.NotFound(w, r)
				return
			}
		}
		if next == nil {
			http.NotFound(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func redirectFlutterWeb(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Security-Policy", flutterContentSecurityPolicy)
	location := "/flutter_web/"
	if r != nil && r.URL != nil && r.URL.RawQuery != "" {
		location += "?" + r.URL.RawQuery
	}
	http.Redirect(w, r, location, http.StatusMovedPermanently)
}

// flutterStaticHandler serves the release output rooted at
// STATIC_ROOT/flutter_web. It is separate from strictStaticHandler because
// Flutter's release output contains binary and shader extensions that must
// not become part of the legacy root allowlist.
func flutterStaticHandler(staticRoot, uploadRoot string) http.Handler {
	staticRootAbs, _ := filepath.Abs(staticRoot)
	uploadRootAbs, _ := filepath.Abs(uploadRoot)
	staticRootReal := resolvedPath(staticRootAbs)
	uploadRootReal := resolvedPath(uploadRootAbs)
	flutterRootAbs := filepath.Join(staticRootAbs, "flutter_web")
	flutterRootReal := resolvedPath(flutterRootAbs)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", flutterContentSecurityPolicy)
		if r == nil || r.URL == nil {
			http.NotFound(w, r)
			return
		}
		rawPath := r.URL.Path
		if !safeFlutterURLPath(rawPath) {
			http.NotFound(w, r)
			return
		}

		relative := strings.TrimPrefix(rawPath, "/flutter_web/")
		if relative == "" {
			relative = "index.html"
		}
		candidate := filepath.Join(flutterRootAbs, filepath.FromSlash(relative))
		if sameOrChildPath(candidate, uploadRootAbs) || sameOrChildPath(candidate, uploadRootReal) {
			http.NotFound(w, r)
			return
		}

		info, err := os.Stat(candidate)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if info.IsDir() {
			// Do not expose a directory listing. A directory is usable only
			// when it has a regular index file, just like the legacy handler.
			indexPath := filepath.Join(candidate, "index.html")
			indexInfo, indexErr := os.Stat(indexPath)
			if indexErr != nil || !indexInfo.Mode().IsRegular() ||
				!safeFlutterExtension(indexPath) ||
				!safeFlutterNoticePath(indexPath, flutterRootAbs) ||
				!safeResolvedFlutterPath(indexPath, staticRootReal, flutterRootReal, uploadRootReal) {
				http.NotFound(w, r)
				return
			}
			if rawPath != "/flutter_web/" && !strings.HasSuffix(rawPath, "/") {
				redirect := rawPath + "/"
				if r.URL.RawQuery != "" {
					redirect += "?" + r.URL.RawQuery
				}
				http.Redirect(w, r, redirect, http.StatusMovedPermanently)
				return
			}
			candidate = indexPath
			info = indexInfo
		} else if !info.Mode().IsRegular() || !safeFlutterExtension(candidate) || !safeFlutterNoticePath(candidate, flutterRootAbs) {
			http.NotFound(w, r)
			return
		}
		if !safeResolvedFlutterPath(candidate, staticRootReal, flutterRootReal, uploadRootReal) {
			http.NotFound(w, r)
			return
		}

		file, err := os.Open(candidate)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer file.Close()
		if contentType := flutterContentType(candidate); contentType != "" {
			w.Header().Set("Content-Type", contentType)
		}
		w.Header().Set("Cache-Control", flutterCacheControl(candidate))
		http.ServeContent(w, r, filepath.Base(candidate), info.ModTime(), file)
	})
}

func safeFlutterURLPath(rawPath string) bool {
	return strings.HasPrefix(rawPath, "/flutter_web/") && safeStaticURLPath(rawPath)
}

func safeFlutterExtension(filePath string) bool {
	base := filepath.Base(filePath)
	if base == "NOTICES" || base == "NOTICES.Z" {
		return true
	}
	switch strings.ToLower(filepath.Ext(filePath)) {
	case ".bin", ".frag", ".mjs", ".wasm":
		return true
	}
	return safeStaticExtension(filePath)
}

func safeFlutterNoticePath(filePath, flutterRoot string) bool {
	base := filepath.Base(filePath)
	if base != "NOTICES" && base != "NOTICES.Z" {
		return true
	}
	relative, err := filepath.Rel(filepath.Clean(flutterRoot), filepath.Clean(filePath))
	if err != nil {
		return false
	}
	return relative == filepath.Join("assets", base)
}

func safeResolvedFlutterPath(filePath, staticRoot, flutterRoot, uploadRoot string) bool {
	resolved := resolvedPath(filePath)
	return sameOrChildPath(resolved, staticRoot) &&
		sameOrChildPath(resolved, flutterRoot) &&
		!sameOrChildPath(resolved, uploadRoot)
}

func flutterContentType(filePath string) string {
	switch strings.ToLower(filepath.Ext(filePath)) {
	case ".wasm":
		return "application/wasm"
	case ".bin":
		return "application/octet-stream"
	case ".frag":
		return "text/plain; charset=utf-8"
	case ".js", ".mjs":
		return "text/javascript; charset=utf-8"
	case ".html":
		return "text/html; charset=utf-8"
	}
	return mime.TypeByExtension(strings.ToLower(filepath.Ext(filePath)))
}

func flutterCacheControl(filePath string) string {
	base := strings.ToLower(filepath.Base(filePath))
	if base == "index.html" || strings.Contains(base, "bootstrap") ||
		strings.Contains(base, "service_worker") || strings.Contains(base, "service-worker") ||
		base == "version" || strings.HasPrefix(base, "version.") {
		return "no-cache"
	}
	return "public, max-age=300"
}

// strictStaticHandler serves only known browser assets. The copied project
// uses the project root as its default STATIC_ROOT, which also contains PHP,
// SQL, Markdown, environment, and Go source files. A plain FileServer would
// disclose those files (including database credentials in PHP config), so the
// fallback validates every URL and resolved filesystem path before opening it.
func strictStaticHandler(staticRoot, uploadRoot string) http.Handler {
	staticRootAbs, _ := filepath.Abs(staticRoot)
	uploadRootAbs, _ := filepath.Abs(uploadRoot)
	staticRootReal := resolvedPath(staticRootAbs)
	uploadRootReal := resolvedPath(uploadRootAbs)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r == nil || r.URL == nil {
			http.NotFound(w, r)
			return
		}
		rawPath := r.URL.Path
		if !safeStaticURLPath(rawPath) {
			http.NotFound(w, r)
			return
		}
		requestPath := path.Clean(rawPath)
		relative := strings.TrimPrefix(requestPath, "/")
		candidate := filepath.Join(staticRootAbs, filepath.FromSlash(relative))
		if sameOrChildPath(candidate, uploadRootAbs) || sameOrChildPath(candidate, uploadRootReal) {
			http.NotFound(w, r)
			return
		}

		info, err := os.Stat(candidate)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		if info.IsDir() {
			// Directories are never listed. They are usable only when they have
			// a regular index.html, which is itself subject to all checks.
			indexPath := filepath.Join(candidate, "index.html")
			indexInfo, indexErr := os.Stat(indexPath)
			if indexErr != nil || !indexInfo.Mode().IsRegular() {
				http.NotFound(w, r)
				return
			}
			if !safeStaticExtension(indexPath) || !safeResolvedStaticPath(indexPath, staticRootReal, uploadRootReal) {
				http.NotFound(w, r)
				return
			}
			if rawPath != "/" && !strings.HasSuffix(rawPath, "/") {
				// Preserve relative-link semantics for directory index pages.
				redirect := rawPath + "/"
				if r.URL.RawQuery != "" {
					redirect += "?" + r.URL.RawQuery
				}
				http.Redirect(w, r, redirect, http.StatusMovedPermanently)
				return
			}
			candidate = indexPath
			info = indexInfo
		} else if !info.Mode().IsRegular() || !safeStaticExtension(candidate) {
			http.NotFound(w, r)
			return
		}
		if !safeResolvedStaticPath(candidate, staticRootReal, uploadRootReal) {
			http.NotFound(w, r)
			return
		}

		file, err := os.Open(candidate)
		if err != nil {
			http.NotFound(w, r)
			return
		}
		defer file.Close()
		http.ServeContent(w, r, filepath.Base(candidate), info.ModTime(), file)
	})
}

var allowedStaticExtensions = map[string]struct{}{
	".css": {}, ".gif": {}, ".html": {}, ".ico": {},
	".jpeg": {}, ".jpg": {}, ".js": {}, ".json": {}, ".otf": {},
	".png": {}, ".svg": {}, ".ttf": {}, ".webp": {}, ".woff": {},
	".woff2": {}, ".wxml": {}, ".wxss": {},
}

var blockedStaticSegments = map[string]struct{}{
	"api": {}, "cmd": {}, "internal": {}, "migrations": {}, "nginx": {},
	"scripts": {}, "sql": {}, "uploads": {},
}

var reservedWindowsSegments = map[string]struct{}{
	"aux": {}, "clock$": {}, "con": {}, "nul": {}, "prn": {},
	"com1": {}, "com2": {}, "com3": {}, "com4": {}, "com5": {},
	"com6": {}, "com7": {}, "com8": {}, "com9": {},
	"lpt1": {}, "lpt2": {}, "lpt3": {}, "lpt4": {}, "lpt5": {},
	"lpt6": {}, "lpt7": {}, "lpt8": {}, "lpt9": {},
}

func safeStaticURLPath(rawPath string) bool {
	if rawPath == "" {
		return false
	}
	// URL.Path is decoded by net/url. Reject backslashes in both the decoded
	// path and escaped representation so Windows separators cannot become a
	// second traversal syntax.
	if strings.Contains(rawPath, "\\") || strings.Contains(strings.ToLower(rawPath), "%5c") {
		return false
	}
	if !strings.HasPrefix(rawPath, "/") || strings.IndexByte(rawPath, 0) >= 0 {
		return false
	}
	cleaned := path.Clean(rawPath)
	canonical := cleaned
	if strings.HasSuffix(rawPath, "/") && cleaned != "/" {
		canonical += "/"
	}
	// Do not silently normalize duplicate separators or dot segments. An
	// explicit rejection is easier to reason about than a redirect that could
	// change which policy is applied.
	if canonical != rawPath {
		return false
	}
	if cleaned == "/" {
		return true
	}
	for _, segment := range strings.Split(strings.TrimPrefix(cleaned, "/"), "/") {
		if !safeStaticSegment(segment) {
			return false
		}
	}
	return true
}

func safeStaticSegment(segment string) bool {
	if segment == "" || strings.HasPrefix(segment, ".") {
		return false
	}
	// A second decoder or Windows filesystem normalization must not turn a
	// harmless-looking segment into a hidden or reserved path. Percent signs
	// are rejected after net/url has already performed its one decode pass.
	if strings.Contains(segment, "%") || strings.ContainsAny(segment, "\x00:*?<>|") {
		return false
	}
	// NTFS ignores trailing ASCII dots and spaces in path components, so
	// uploads./ and uploads%20/ could otherwise alias the private uploads dir.
	if strings.TrimRight(segment, ". ") != segment {
		return false
	}
	lower := strings.ToLower(segment)
	if _, blocked := blockedStaticSegments[lower]; blocked || isWindowsReservedSegment(lower) {
		return false
	}
	// Reject the short-name suffix used by Windows 8.3 aliases (for example,
	// UPLOADS~1). This is intentionally conservative for static URLs.
	if hasWindowsShortNameSuffix(lower) {
		return false
	}
	return true
}

func isWindowsReservedSegment(segment string) bool {
	base := strings.SplitN(strings.TrimRight(segment, ". "), ".", 2)[0]
	_, reserved := reservedWindowsSegments[base]
	return reserved
}

func hasWindowsShortNameSuffix(segment string) bool {
	tilde := strings.LastIndexByte(segment, '~')
	if tilde < 0 || tilde == len(segment)-1 {
		return false
	}
	for _, char := range segment[tilde+1:] {
		if char < '0' || char > '9' {
			return false
		}
	}
	return true
}

func safeStaticExtension(filePath string) bool {
	_, allowed := allowedStaticExtensions[strings.ToLower(filepath.Ext(filePath))]
	return allowed
}

func resolvedPath(filePath string) string {
	if resolved, err := filepath.EvalSymlinks(filePath); err == nil {
		return filepath.Clean(resolved)
	}
	return filepath.Clean(filePath)
}

func safeResolvedStaticPath(filePath, staticRoot, uploadRoot string) bool {
	resolved := resolvedPath(filePath)
	return sameOrChildPath(resolved, staticRoot) && !sameOrChildPath(resolved, uploadRoot)
}

func sameOrChildPath(candidate, parent string) bool {
	if candidate == "" || parent == "" {
		return false
	}
	relative, err := filepath.Rel(filepath.Clean(parent), filepath.Clean(candidate))
	if err != nil {
		return false
	}
	return relative == "." || (relative != ".." && !strings.HasPrefix(relative, ".."+string(os.PathSeparator)))
}

// Logger returns the optional logger supplied during construction. It is
// intentionally exposed as a method so feature packages need not know the
// Server's internal layout.
func (s *Server) Logger() *log.Logger {
	if s == nil {
		return nil
	}
	if s.logger != nil {
		return s.logger
	}
	return log.New(os.Stderr, "hemophilia-go ", log.LstdFlags)
}
