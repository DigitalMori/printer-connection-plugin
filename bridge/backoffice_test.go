package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const shop = "https://shop.example"

func testServer(t *testing.T) http.Handler {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	cfg := `{"listen":"127.0.0.1:9180","allowed_origins":["https://shop.example"],
	  "printers":[{"id":"p1","name":"Banco","type":"network","host":"192.168.1.50","port":9100,"dpi":203}]}`
	if err := os.WriteFile(path, []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	srv, err := newHTTPServer(path)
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
		rec.Header().Get("Access-Control-Allow-Methods") != "" {
		t.Fatalf("preflight from another site must be refused: %d %v", rec.Code, rec.Header())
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

func TestPanelAPIStaysSameOrigin(t *testing.T) {
	h := testServer(t)
	body := `{"origins":["https://evil.example"]}`
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:9180/api/origins", strings.NewReader(body))
	req.Host = "127.0.0.1:9180"
	req.Header.Set("Origin", shop) // even an allowed site cannot change the configuration
	req.Header.Set("X-Print-Bridge", "1")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("panel API from a site: %d %s", rec.Code, rec.Body)
	}
}

func TestNormalizeOrigin(t *testing.T) {
	if o, err := normalizeOrigin(" https://WWW.Shop.example/ "); err != nil || o != "https://www.shop.example" {
		t.Fatalf("got %q %v", o, err)
	}
	for _, bad := range []string{"shop.example", "ftp://shop.example", "https://shop.example/admin", "https://u@shop.example"} {
		if _, err := normalizeOrigin(bad); err == nil {
			t.Fatalf("%q must be refused", bad)
		}
	}
}
