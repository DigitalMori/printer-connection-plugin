package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const (
	shop      = "https://shop.example"
	testToken = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
)

func testServer(t *testing.T) http.Handler {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	cfg := `{"listen":"127.0.0.1:9180","allowed_origins":["https://shop.example"],
	  "printers":[{"id":"p1","name":"Banco","type":"network","host":"192.168.1.50","port":9100,"dpi":203}]}`
	if err := os.WriteFile(path, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	srv, err := newHTTPServer(path, testToken)
	if err != nil {
		t.Fatal(err)
	}
	return srv.Handler
}

func call(h http.Handler, method, path, origin, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "http://127.0.0.1:9180"+path, strings.NewReader(body))
	req.Host = "127.0.0.1:9180"
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestBackofficePreflightOnlyForAllowedSites(t *testing.T) {
	h := testServer(t)
	rec := call(h, http.MethodOptions, "/api/v1/print", shop, "")
	if rec.Code != http.StatusNoContent || rec.Header().Get("Access-Control-Allow-Origin") != shop ||
		rec.Header().Get("Access-Control-Allow-Headers") != "Content-Type" {
		t.Fatalf("preflight from allowed site: %d %v", rec.Code, rec.Header())
	}
	if rec := call(h, http.MethodOptions, "/api/v1/print", "https://evil.example", ""); rec.Code != http.StatusForbidden ||
		rec.Header().Get("Access-Control-Allow-Origin") != "" ||
		rec.Header().Get("Access-Control-Allow-Methods") != "" {
		t.Fatalf("preflight from another site must be refused without ACAO: %d %v", rec.Code, rec.Header())
	}
}

func TestBackofficePrintersHideAddresses(t *testing.T) {
	h := testServer(t)
	rec := call(h, http.MethodGet, "/api/v1/printers", shop, "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"name":"Banco"`) {
		t.Fatalf("printers: %d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "192.168.1.50") {
		t.Fatalf("addresses must not leave the bridge: %s", rec.Body)
	}
	if rec := call(h, http.MethodGet, "/api/v1/printers", "", ""); rec.Code != http.StatusForbidden {
		t.Fatalf("no Origin: %d", rec.Code)
	}
}

func TestBackofficePrintRequiresJSONContentType(t *testing.T) {
	h := testServer(t)
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:9180/api/v1/print", strings.NewReader(`{"printer":"p1","zpl":"^XA^XZ"}`))
	req.Host = "127.0.0.1:9180"
	req.Header.Set("Origin", shop)
	req.Header.Set("Content-Type", "text/plain")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("text/plain POST must be rejected with 415, got %d %s", rec.Code, rec.Body)
	}
}

func TestPanelAPIStaysSameOrigin(t *testing.T) {
	h := testServer(t)
	body := `{"origins":["https://evil.example"]}`
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:9180/api/origins", strings.NewReader(body))
	req.Host = "127.0.0.1:9180"
	req.Header.Set("Origin", shop) // even an allowed site cannot change the configuration
	req.Header.Set("X-Print-Bridge", "1")
	req.Header.Set("X-Print-Bridge-Token", testToken)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("panel API from a site: %d %s", rec.Code, rec.Body)
	}
}

func TestPanelAPIRequiresToken(t *testing.T) {
	h := testServer(t)
	for _, tok := range []string{"", "wrong-token", testToken[:len(testToken)-1] + "0"} {
		req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:9180/api/config", nil)
		req.Host = "127.0.0.1:9180"
		req.Header.Set("X-Print-Bridge", "1")
		if tok != "" {
			req.Header.Set("X-Print-Bridge-Token", tok)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("token %q must be rejected with 401, got %d %s", tok, rec.Code, rec.Body)
		}
	}

	req := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:9180/api/config", nil)
	req.Host = "127.0.0.1:9180"
	req.Header.Set("X-Print-Bridge", "1")
	req.Header.Set("X-Print-Bridge-Token", testToken)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("valid token must be accepted, got %d %s", rec.Code, rec.Body)
	}
}

func TestAlreadyRunningVerifiesBridgeIdentity(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	path := filepath.Join(t.TempDir(), "config.json")
	cfg := `{"listen":"` + addr + `","allowed_origins":[],"printers":[]}`
	if err := os.WriteFile(path, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	srv, err := newHTTPServer(path, testToken)
	if err != nil {
		t.Fatal(err)
	}
	go srv.Serve(ln)
	t.Cleanup(func() { _ = srv.Close() })

	if !alreadyRunning(addr, testToken) {
		t.Fatal("expected alreadyRunning to verify genuine bridge with valid token")
	}
	if alreadyRunning(addr, "") || alreadyRunning(addr, "deadbeef") {
		t.Fatal("alreadyRunning must reject missing or wrong token")
	}

	// A rogue local HTTP server on a port must NOT be treated as a running bridge.
	rogue := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("<html>evil</html>"))
	}))
	t.Cleanup(rogue.Close)
	rogueAddr := strings.TrimPrefix(rogue.URL, "http://")
	if alreadyRunning(rogueAddr, testToken) {
		t.Fatal("alreadyRunning must reject a rogue server")
	}
}

func TestTokenFilePermissionsAndLifecycle(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	if err := writeToken(cfgPath, testToken); err != nil {
		t.Fatal(err)
	}
	if got := readToken(cfgPath); got != testToken {
		t.Fatalf("readToken = %q, want %q", got, testToken)
	}
	if runtime.GOOS != "windows" {
		fi, err := os.Stat(tokenPath(cfgPath))
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm() != 0o600 {
			t.Fatalf("token file perm = %o, want 0600", fi.Mode().Perm())
		}
	}
	removeToken(cfgPath)
	if got := readToken(cfgPath); got != "" {
		t.Fatalf("expected empty token after remove, got %q", got)
	}
}

func TestPanelRedirectFilePermissionsAndCleanup(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	panel := panelURL("127.0.0.1:9180", testToken)
	p, err := writePanelRedirect(cfgPath, panel)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		fi, err := os.Stat(p)
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm() != 0o600 {
			t.Fatalf("redirect file perm = %o, want 0600", fi.Mode().Perm())
		}
	}
	data, err := os.ReadFile(p)
	if err != nil || !strings.Contains(string(data), panel) {
		t.Fatalf("redirect file missing panel URL: %v %s", err, data)
	}
	removeToken(cfgPath)
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatalf("expected redirect file to be removed on shutdown")
	}
}

func TestRotatingLogCapsSize(t *testing.T) {
	path := filepath.Join(t.TempDir(), "printbridge.log")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rl := &rotatingLog{f: f, maxBytes: 32}
	for i := 0; i < 10; i++ {
		if _, err := rl.Write([]byte("0123456789\n")); err != nil {
			t.Fatal(err)
		}
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Size() > 32 {
		t.Fatalf("log exceeded maxBytes: %d", fi.Size())
	}
}

func TestNormalizeOrigin(t *testing.T) {
	if len(defaultConfig().AllowedOrigins) != 0 {
		t.Fatalf("defaultConfig must not pre-authorize third-party origins: %v", defaultConfig().AllowedOrigins)
	}
	for _, tc := range []struct{ in, want string }{
		{" https://WWW.Shop.example/ ", "https://www.shop.example"},
		{"http://localhost:8000", "http://localhost:8000"},
		{"http://127.0.0.1:8000/", "http://127.0.0.1:8000"},
		{"http://[::1]:8000", "http://[::1]:8000"},
	} {
		if o, err := normalizeOrigin(tc.in); err != nil || o != tc.want {
			t.Fatalf("normalizeOrigin(%q) = (%q, %v), want (%q, nil)", tc.in, o, err, tc.want)
		}
	}
	for _, bad := range []string{"shop.example", "http://shop.example", "http://192.168.1.10:8000", "ftp://shop.example", "https://shop.example/admin", "https://u@shop.example"} {
		if _, err := normalizeOrigin(bad); err == nil {
			t.Fatalf("%q must be refused", bad)
		}
	}
}
