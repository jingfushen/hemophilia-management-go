package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hemophilia-go/internal/config"
)

func TestServerHealthAndRegistrar(t *testing.T) {
	root := t.TempDir()
	uploadRoot := filepath.Join(root, "private-uploads")
	if err := os.MkdirAll(uploadRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "index.html"), []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(uploadRoot, "secret.dcm"), []byte("private"), 0o600); err != nil {
		t.Fatal(err)
	}
	app := New(config.Config{StaticRoot: root, UploadRoot: uploadRoot}, RegistrarFunc(func(mux *http.ServeMux) {
		mux.HandleFunc("/api/test", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		})
	}))

	health := httptest.NewRecorder()
	app.ServeHTTP(health, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if health.Code != http.StatusOK {
		t.Fatalf("health status = %d, want 200", health.Code)
	}
	var body struct {
		Success bool `json:"success"`
		Data    struct {
			Status string `json:"status"`
		} `json:"data"`
	}
	if err := json.Unmarshal(health.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode health: %v", err)
	}
	if !body.Success || body.Data.Status != "ok" {
		t.Fatalf("unexpected health body: %s", health.Body.String())
	}

	registered := httptest.NewRecorder()
	app.ServeHTTP(registered, httptest.NewRequest(http.MethodGet, "/api/test", nil))
	if registered.Code != http.StatusNoContent {
		t.Fatalf("registered status = %d, want 204", registered.Code)
	}

	static := httptest.NewRecorder()
	app.ServeHTTP(static, httptest.NewRequest(http.MethodGet, "/", nil))
	if static.Code != http.StatusOK || static.Body.String() != "hello" {
		t.Fatalf("static response = %d %q", static.Code, static.Body.String())
	}

	private := httptest.NewRecorder()
	app.ServeHTTP(private, httptest.NewRequest(http.MethodGet, "/private-uploads/secret.dcm", nil))
	if private.Code != http.StatusNotFound || strings.Contains(private.Body.String(), "private") {
		t.Fatalf("private static response = %d %q", private.Code, private.Body.String())
	}
	legacyUploads := httptest.NewRecorder()
	app.ServeHTTP(legacyUploads, httptest.NewRequest(http.MethodGet, "/uploads/secret.dcm", nil))
	if legacyUploads.Code != http.StatusNotFound || strings.Contains(legacyUploads.Body.String(), "private") {
		t.Fatalf("legacy uploads response = %d %q", legacyUploads.Code, legacyUploads.Body.String())
	}
	traversal := httptest.NewRecorder()
	app.ServeHTTP(traversal, httptest.NewRequest(http.MethodGet, "/uploads/../index.html", nil))
	if traversal.Code != http.StatusNotFound || strings.Contains(traversal.Body.String(), "hello") {
		t.Fatalf("uploads traversal response = %d %q", traversal.Code, traversal.Body.String())
	}
}

func TestServerMethodCORSAndSecurity(t *testing.T) {
	app := New(config.Config{StaticRoot: t.TempDir(), CORSAllowedOrigins: []string{"https://client.example"}})

	method := httptest.NewRecorder()
	app.ServeHTTP(method, httptest.NewRequest(http.MethodPost, "/healthz", nil))
	if method.Code != http.StatusMethodNotAllowed || method.Header().Get("Allow") != "GET, HEAD" {
		t.Fatalf("method response = %d, allow %q", method.Code, method.Header().Get("Allow"))
	}
	if method.Header().Get("X-Content-Type-Options") != "nosniff" || method.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("security headers missing: %#v", method.Header())
	}
	csp := method.Header().Get("Content-Security-Policy")
	for _, directive := range []string{
		"default-src 'self'",
		"object-src 'none'",
		"base-uri 'self'",
		"frame-ancestors 'none'",
		"script-src 'self' 'unsafe-inline'",
		"script-src-attr 'unsafe-inline'",
		"style-src 'self' 'unsafe-inline'",
		"style-src-attr 'unsafe-inline'",
		"connect-src 'self'",
		"img-src 'self' data: blob:",
		"font-src 'self'",
		"worker-src 'self' blob:",
		"form-action 'self'",
	} {
		if !strings.Contains(csp, directive) {
			t.Errorf("CSP missing %q: %q", directive, csp)
		}
	}
	for _, token := range strings.Fields(strings.NewReplacer(";", " ", "'", "").Replace(csp)) {
		if token == "https:" || token == "*" || token == "https://evil.example" {
			t.Errorf("CSP unexpectedly allows broad or untrusted source %q: %q", token, csp)
		}
		if strings.HasPrefix(token, "https://") {
			t.Errorf("legacy CSP must not allow an external origin after vendoring assets: %q", token)
		}
	}

	preflight := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodOptions, "/healthz", nil)
	request.Header.Set("Origin", "https://client.example")
	request.Header.Set("Access-Control-Request-Method", "GET")
	app.ServeHTTP(preflight, request)
	if preflight.Code != http.StatusNoContent || preflight.Header().Get("Access-Control-Allow-Origin") != "https://client.example" {
		t.Fatalf("preflight response = %d %#v", preflight.Code, preflight.Header())
	}

	disallowed := httptest.NewRecorder()
	request = httptest.NewRequest(http.MethodOptions, "/healthz", nil)
	request.Header.Set("Origin", "https://evil.example")
	app.ServeHTTP(disallowed, request)
	if disallowed.Code != http.StatusForbidden || strings.Contains(disallowed.Header().Get("Access-Control-Allow-Origin"), "evil") {
		t.Fatalf("disallowed response = %d %#v", disallowed.Code, disallowed.Header())
	}
}

func TestStaticFallbackAllowlist(t *testing.T) {
	root := t.TempDir()
	uploadRoot := filepath.Join(root, "uploads")
	if err := os.MkdirAll(uploadRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	write := func(relative, contents string) {
		path := filepath.Join(root, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("index.html", "index")
	write("assets/app.js", "console.log('ok')")
	write("assets/app.css", "body { color: red }")
	write("assets/settings.json", `{"ok":true}`)
	write("api/includes/config.php", "DB_PASS=must-not-leak")
	write(".git/config", "[remote]\nurl=secret")
	write("go.mod", "module secret")
	write("SQL/hemophilia_db.sql", "CREATE TABLE secret")
	write("internal/secret.js", "secret")
	write("docs/readme.md", "secret")
	write("uploads/file.png", "private")

	app := New(config.Config{StaticRoot: root, UploadRoot: uploadRoot})
	assertStatus := func(urlPath string, want int) {
		recorder := httptest.NewRecorder()
		app.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, urlPath, nil))
		if recorder.Code != want {
			t.Errorf("GET %s status = %d, want %d (body %q)", urlPath, recorder.Code, want, recorder.Body.String())
		}
		if want != http.StatusOK && strings.Contains(recorder.Body.String(), "must-not-leak") {
			t.Errorf("GET %s leaked PHP configuration", urlPath)
		}
	}

	assertStatus("/", http.StatusOK)
	assertStatus("/index.html", http.StatusOK)
	assertStatus("/assets/app.js", http.StatusOK)
	assertStatus("/assets/app.css", http.StatusOK)
	assertStatus("/assets/settings.json", http.StatusOK)
	for _, blocked := range []string{
		"/api/includes/config.php",
		"/.git/config",
		"/go.mod",
		"/SQL/hemophilia_db.sql",
		"/internal/secret.js",
		"/docs/readme.md",
		"/uploads/file.png",
		"/uploads%2e/file.png",
		"/uploads%20/file.png",
		"/UPLOADS~1/file.png",
		"/assets%5capp.js",
	} {
		assertStatus(blocked, http.StatusNotFound)
	}
}

func TestFlutterWebHostingCoexistsWithLegacyRootAndAPIs(t *testing.T) {
	root := t.TempDir()
	write := func(relative, contents string) {
		filePath := filepath.Join(root, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(filePath), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filePath, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("index.html", "legacy root")
	write("flutter_web/index.html", "flutter root")
	write("flutter_web/assets/app.js", "console.log('flutter')")

	app := New(config.Config{StaticRoot: root, UploadRoot: filepath.Join(root, "uploads")}, RegistrarFunc(func(mux *http.ServeMux) {
		mux.HandleFunc("/api/priority", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		})
	}))

	legacy := httptest.NewRecorder()
	app.ServeHTTP(legacy, httptest.NewRequest(http.MethodGet, "/", nil))
	if legacy.Code != http.StatusOK || legacy.Body.String() != "legacy root" {
		t.Fatalf("legacy root response = %d %q", legacy.Code, legacy.Body.String())
	}

	redirect := httptest.NewRecorder()
	app.ServeHTTP(redirect, httptest.NewRequest(http.MethodGet, "/flutter_web?route=home", nil))
	if redirect.Code != http.StatusMovedPermanently || redirect.Header().Get("Location") != "/flutter_web/?route=home" {
		t.Fatalf("Flutter redirect = %d Location %q", redirect.Code, redirect.Header().Get("Location"))
	}

	flutter := httptest.NewRecorder()
	app.ServeHTTP(flutter, httptest.NewRequest(http.MethodGet, "/flutter_web/", nil))
	if flutter.Code != http.StatusOK || flutter.Body.String() != "flutter root" {
		t.Fatalf("Flutter root response = %d %q", flutter.Code, flutter.Body.String())
	}

	api := httptest.NewRecorder()
	app.ServeHTTP(api, httptest.NewRequest(http.MethodGet, "/api/priority", nil))
	if api.Code != http.StatusNoContent {
		t.Fatalf("API priority response = %d, want 204", api.Code)
	}

	// Hash routing means the server only needs to serve real files. A client
	// route is a 404 rather than an SPA fallback to Flutter index.html.
	clientRoute := httptest.NewRecorder()
	clientRequest := httptest.NewRequest(http.MethodGet, "/flutter_web/", nil)
	clientRequest.URL.Fragment = "/home"
	app.ServeHTTP(clientRoute, clientRequest)
	if clientRoute.Code != http.StatusOK {
		t.Fatalf("hash route request = %d, want 200 for the index URL", clientRoute.Code)
	}
	missingRoute := httptest.NewRecorder()
	app.ServeHTTP(missingRoute, httptest.NewRequest(http.MethodGet, "/flutter_web/dashboard", nil))
	if missingRoute.Code != http.StatusNotFound {
		t.Fatalf("missing Flutter route = %d, want 404", missingRoute.Code)
	}
}

func TestFlutterWebAssetsMIMEHeadAndCachePolicy(t *testing.T) {
	root := t.TempDir()
	write := func(relative, contents string) {
		filePath := filepath.Join(root, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(filePath), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filePath, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("flutter_web/index.html", "index")
	write("flutter_web/flutter_bootstrap.js", "bootstrap")
	write("flutter_web/flutter_service_worker.js", "service worker")
	write("flutter_web/version.json", "version")
	write("flutter_web/main.mjs", "module")
	write("flutter_web/assets/data.bin", "binary")
	write("flutter_web/canvaskit/canvaskit.wasm", "wasm")
	write("flutter_web/shaders/gradient.frag", "frag")

	app := New(config.Config{StaticRoot: root, UploadRoot: filepath.Join(root, "uploads")})
	assets := []struct {
		path        string
		contentType string
		body        string
		cache       string
	}{
		{"/flutter_web/index.html", "text/html; charset=utf-8", "index", "no-cache"},
		{"/flutter_web/flutter_bootstrap.js", "text/javascript; charset=utf-8", "bootstrap", "no-cache"},
		{"/flutter_web/flutter_service_worker.js", "text/javascript; charset=utf-8", "service worker", "no-cache"},
		{"/flutter_web/version.json", "application/json", "version", "no-cache"},
		{"/flutter_web/main.mjs", "text/javascript; charset=utf-8", "module", "max-age=300"},
		{"/flutter_web/assets/data.bin", "application/octet-stream", "binary", "max-age=300"},
		{"/flutter_web/canvaskit/canvaskit.wasm", "application/wasm", "wasm", "max-age=300"},
		{"/flutter_web/shaders/gradient.frag", "text/plain; charset=utf-8", "frag", "max-age=300"},
	}
	for _, test := range assets {
		recorder := httptest.NewRecorder()
		app.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, test.path, nil))
		if recorder.Code != http.StatusOK || recorder.Body.String() != test.body {
			t.Errorf("GET %s = %d %q, want 200 %q", test.path, recorder.Code, recorder.Body.String(), test.body)
		}
		if got := recorder.Header().Get("Content-Type"); got != test.contentType {
			t.Errorf("GET %s Content-Type = %q, want %q", test.path, got, test.contentType)
		}
		if got := recorder.Header().Get("Cache-Control"); !strings.Contains(got, test.cache) {
			t.Errorf("GET %s Cache-Control = %q, want %q", test.path, got, test.cache)
		}

		head := httptest.NewRecorder()
		app.ServeHTTP(head, httptest.NewRequest(http.MethodHead, test.path, nil))
		if head.Code != http.StatusOK || head.Body.Len() != 0 {
			t.Errorf("HEAD %s = %d body length %d, want 200 and empty body", test.path, head.Code, head.Body.Len())
		}
		if got := head.Header().Get("Content-Length"); got == "" {
			t.Errorf("HEAD %s did not include Content-Length", test.path)
		}
	}
}

func TestFlutterWebAllowlistTraversalAndHeaders(t *testing.T) {
	root := t.TempDir()
	write := func(relative, contents string) {
		filePath := filepath.Join(root, filepath.FromSlash(relative))
		if err := os.MkdirAll(filepath.Dir(filePath), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filePath, []byte(contents), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("index.html", "legacy secret")
	write("flutter_web/index.html", "flutter")
	write("flutter_web/assets/NOTICES", "notice")
	write("flutter_web/assets/NOTICES.Z", "compressed notice")
	write("flutter_web/assets/readme.txt", "must not serve")
	write("flutter_web/assets/app.js.map", "must not serve")
	write("flutter_web/assets/.env", "must not serve")
	write("flutter_web/assets/config.php", "must not serve")
	write("flutter_web/assets/nested/NOTICES", "must not serve")
	write("flutter_web/assets/uploads/private.bin", "must not serve")
	write("flutter_web/assets/subdir/file.js", "nested")

	app := New(config.Config{StaticRoot: root, UploadRoot: filepath.Join(root, "uploads")})
	get := func(urlPath string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		app.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, urlPath, nil))
		return recorder
	}
	for _, allowed := range []string{"/flutter_web/assets/NOTICES", "/flutter_web/assets/NOTICES.Z"} {
		if recorder := get(allowed); recorder.Code != http.StatusOK {
			t.Errorf("GET %s = %d, want 200", allowed, recorder.Code)
		}
	}
	for _, blocked := range []string{
		"/flutter_web/assets/readme.txt",
		"/flutter_web/assets/app.js.map",
		"/flutter_web/assets/.env",
		"/flutter_web/assets/config.php",
		"/flutter_web/NOTICES",
		"/flutter_web/assets/nested/NOTICES",
		"/flutter_web/assets/uploads/private.bin",
		"/flutter_web/assets/",
		"/flutter_web/../index.html",
		"/flutter_web/assets/../../index.html",
		"/flutter_web/assets%5capp.js",
	} {
		if recorder := get(blocked); recorder.Code != http.StatusNotFound || strings.Contains(recorder.Body.String(), "secret") {
			t.Errorf("GET %s = %d %q, want 404 without disclosure", blocked, recorder.Code, recorder.Body.String())
		}
	}

	flutter := get("/flutter_web/")
	csp := flutter.Header().Get("Content-Security-Policy")
	for _, directive := range []string{"script-src", "'self'", "'wasm-unsafe-eval'", "connect-src 'self'"} {
		if !strings.Contains(csp, directive) {
			t.Errorf("Flutter CSP missing %q: %q", directive, csp)
		}
	}
	for _, forbidden := range []string{"connect-src *", "connect-src https:", "script-src *", "Cross-Origin-Opener-Policy", "Cross-Origin-Embedder-Policy"} {
		if strings.Contains(csp, forbidden) || strings.Contains(flutter.Header().Get(forbidden), forbidden) {
			t.Errorf("Flutter response unexpectedly allows/adds %q: CSP %q headers %#v", forbidden, csp, flutter.Header())
		}
	}
	if flutter.Header().Get("Cross-Origin-Opener-Policy") != "" || flutter.Header().Get("Cross-Origin-Embedder-Policy") != "" {
		t.Fatalf("Flutter response unexpectedly has cross-origin isolation headers: %#v", flutter.Header())
	}
}
