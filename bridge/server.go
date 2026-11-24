// The bridge's local HTTP server.
//
// The bridge listens on loopback only and serves two APIs:
//   - /api/...    its own panel (same-origin only): printers and allowed sites configuration;
//   - /api/v1/... the ZenShop backoffice (CORS, allowed sites only): list printers and print
//     (see backoffice.go).
//
// It sends data only to printers saved in the configuration: on private network addresses, or to
// print queues the OS reports as installed.
package main

import (
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

var version = "dev"

//go:embed web
var webFS embed.FS

const (
	maxJobBytes       = 512 * 1024
	maxConcurrentJobs = 4
)

type Printer struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Type  string `json:"type"`            // ConnNetwork or ConnSystem; empty means network
	Host  string `json:"host,omitempty"`  // network only
	Port  int    `json:"port,omitempty"`  // network only
	Queue string `json:"queue,omitempty"` // system only: OS print queue name
	DPI   int    `json:"dpi"`
}

type Config struct {
	Listen         string    `json:"listen"`
	AllowedOrigins []string  `json:"allowed_origins"`
	Printers       []Printer `json:"printers"`
}

func defaultConfig() Config {
	return Config{
		Listen:         "127.0.0.1:9180",
		AllowedOrigins: []string{},
		Printers:       []Printer{},
	}
}

type server struct {
	mu         sync.Mutex
	cfg        Config
	path       string
	token      string          // per-instance secret required by /api/... (0600 file in config dir)
	selfHosts  map[string]bool // accepted Host headers (anti DNS rebinding)
	transports Transports
	jobSem     chan struct{} // bounds concurrent print/check operations
}

// newHTTPServer loads the configuration and builds the bridge's HTTP server (not listening yet).
func newHTTPServer(cfgPath, token string) (*http.Server, error) {
	cfg, err := loadConfig(cfgPath)
	if err != nil {
		return nil, fmt.Errorf("config %s: %w", cfgPath, err)
	}
	host, port, err := net.SplitHostPort(cfg.Listen)
	if err != nil {
		return nil, fmt.Errorf("listen %q: %w", cfg.Listen, err)
	}
	if !isLoopbackHost(host) {
		return nil, fmt.Errorf("listen %q: only loopback addresses are allowed (127.0.0.1, ::1, localhost)", cfg.Listen)
	}

	s := &server{
		cfg: cfg, path: cfgPath, token: token, transports: defaultTransports(),
		jobSem: make(chan struct{}, maxConcurrentJobs),
		selfHosts: map[string]bool{
			"127.0.0.1:" + port: true, "localhost:" + port: true, "[::1]:" + port: true,
		},
	}

	mux := http.NewServeMux()
	static, _ := fs.Sub(webFS, "web")
	mux.Handle("GET /", http.FileServer(http.FS(static)))
	mux.HandleFunc("GET /api/health", s.api(s.handleHealth))
	mux.HandleFunc("GET /api/config", s.api(s.handleConfig))
	mux.HandleFunc("POST /api/printers", s.api(s.handleSavePrinter))
	mux.HandleFunc("DELETE /api/printers/{id}", s.api(s.handleDeletePrinter))
	mux.HandleFunc("GET /api/system-printers", s.api(s.handleSystemPrinters))
	mux.HandleFunc("POST /api/test", s.api(s.handleTest))
	mux.HandleFunc("POST /api/print", s.api(s.handlePrint))
	mux.HandleFunc("POST /api/origins", s.api(s.handleSaveOrigins))
	// Backoffice API (cross-origin, allowed sites only).
	mux.HandleFunc("GET /api/v1/printers", s.backoffice(s.handlePublicPrinters))
	mux.HandleFunc("OPTIONS /api/v1/printers", s.backoffice(nil))
	mux.HandleFunc("POST /api/v1/print", s.backoffice(s.handlePrint))
	mux.HandleFunc("OPTIONS /api/v1/print", s.backoffice(nil))

	return &http.Server{
		Addr:              cfg.Listen,
		Handler:           s.guard(mux),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
	}, nil
}

// guard rejects foreign Host headers and sets the bridge page's security headers.
func (s *server) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.selfHosts[r.Host] {
			http.Error(w, "forbidden host", http.StatusForbidden)
			return
		}
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; connect-src 'self'; img-src 'self' data:; frame-ancestors 'none'; base-uri 'none'; form-action 'none'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Cache-Control", "no-store")
		next.ServeHTTP(w, r)
	})
}

// api accepts only authenticated same-origin calls from the bridge page: the custom headers force
// a CORS preflight for any other origin (never answered), and the per-instance token prevents other
// local processes or users on the same machine from modifying the bridge configuration.
func (s *server) api(fn func(http.ResponseWriter, *http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Print-Bridge") != "1" {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "missing bridge header"})
			return
		}
		if o := r.Header.Get("Origin"); o != "" {
			u, err := url.Parse(o)
			if err != nil || u.Scheme != "http" || !s.selfHosts[u.Host] {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "foreign origin"})
				return
			}
		}
		if !s.validToken(r.Header.Get("X-Print-Bridge-Token")) {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "sessione del bridge non valida: riapri le impostazioni dall'icona del bridge"})
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, maxJobBytes+4096)
		out, err := fn(w, r)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, out)
	}
}

func (s *server) validToken(got string) bool {
	if s.token == "" || len(got) != len(s.token) {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(s.token)) == 1
}

func (s *server) handleHealth(_ http.ResponseWriter, _ *http.Request) (any, error) {
	return map[string]any{"ok": true, "version": version}, nil
}

func (s *server) handleConfig(_ http.ResponseWriter, _ *http.Request) (any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return map[string]any{"version": version, "allowed_origins": s.cfg.AllowedOrigins, "printers": s.cfg.Printers}, nil
}

func (s *server) handleSavePrinter(_ http.ResponseWriter, r *http.Request) (any, error) {
	var p Printer
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		return nil, errors.New("richiesta non valida")
	}
	p.Name = strings.TrimSpace(p.Name)
	if p.Type == "" {
		p.Type = ConnNetwork
	}
	if p.DPI == 0 {
		p.DPI = 203
	}
	if p.Name == "" || len(p.Name) > 60 {
		return nil, errors.New("nome stampante obbligatorio (max 60 caratteri)")
	}
	if p.DPI != 203 && p.DPI != 300 && p.DPI != 600 {
		return nil, errors.New("risoluzione non valida (203, 300 o 600 dpi)")
	}
	t, err := s.transports.For(p.Type)
	if err != nil {
		return nil, err
	}
	if err := t.Normalize(&p); err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if p.ID == "" {
		p.ID = newID()
		s.cfg.Printers = append(s.cfg.Printers, p)
	} else {
		i := s.indexOf(p.ID)
		if i < 0 {
			return nil, errors.New("stampante non trovata")
		}
		s.cfg.Printers[i] = p
	}
	if err := saveConfig(s.path, s.cfg); err != nil {
		return nil, err
	}
	return s.cfg.Printers, nil
}

func (s *server) handleDeletePrinter(_ http.ResponseWriter, r *http.Request) (any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.indexOf(r.PathValue("id"))
	if i < 0 {
		return nil, errors.New("stampante non trovata")
	}
	s.cfg.Printers = append(s.cfg.Printers[:i], s.cfg.Printers[i+1:]...)
	if err := saveConfig(s.path, s.cfg); err != nil {
		return nil, err
	}
	return s.cfg.Printers, nil
}

// handleSystemPrinters lists the OS print queues, to pick a USB printer from.
func (s *server) handleSystemPrinters(_ http.ResponseWriter, _ *http.Request) (any, error) {
	t, err := s.transports.For(ConnSystem)
	if err != nil {
		return nil, err
	}
	lister, ok := t.(QueueLister)
	if !ok {
		return nil, errors.New("elenco delle stampanti di sistema non disponibile")
	}
	qs, err := lister.Queues()
	if err != nil {
		return nil, err
	}
	return map[string][]string{"printers": qs}, nil
}

type jobRequest struct {
	Printer string `json:"printer"`
	ZPL     string `json:"zpl"`
}

func (s *server) acquireJobSlot() (func(), error) {
	select {
	case s.jobSem <- struct{}{}:
		return func() { <-s.jobSem }, nil
	default:
		return nil, errors.New("troppi lavori di stampa contemporanei: riprova tra poco")
	}
}

func (s *server) handleTest(_ http.ResponseWriter, r *http.Request) (any, error) {
	release, err := s.acquireJobSlot()
	if err != nil {
		return nil, err
	}
	defer release()
	var req jobRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return nil, errors.New("richiesta non valida")
	}
	p, t, err := s.printer(req.Printer)
	if err != nil {
		return nil, err
	}
	if err := t.Check(p); err != nil {
		return nil, err
	}
	return map[string]bool{"ok": true}, nil
}

func (s *server) handlePrint(_ http.ResponseWriter, r *http.Request) (any, error) {
	release, err := s.acquireJobSlot()
	if err != nil {
		return nil, err
	}
	defer release()
	var req jobRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return nil, errors.New("richiesta non valida")
	}
	if req.ZPL == "" || len(req.ZPL) > maxJobBytes {
		return nil, errors.New("lavoro di stampa vuoto o troppo grande")
	}
	if !isValidZPL(req.ZPL) {
		return nil, errors.New("il lavoro non è ZPL/BPL-Z valido")
	}
	p, t, err := s.printer(req.Printer)
	if err != nil {
		return nil, err
	}
	if err := t.Send(p, []byte(req.ZPL)); err != nil {
		return nil, err
	}
	log.Printf("job sent to %s (%s), %d bytes", p.Name, t.Describe(p), len(req.ZPL))
	return map[string]bool{"ok": true}, nil
}

// printer returns a configured printer with the transport for its connection type.
func (s *server) printer(id string) (Printer, Transport, error) {
	s.mu.Lock()
	i := s.indexOf(id)
	var p Printer
	if i >= 0 {
		p = s.cfg.Printers[i]
	}
	s.mu.Unlock()
	if i < 0 {
		return Printer{}, nil, errors.New("stampante non configurata nel bridge")
	}
	t, err := s.transports.For(p.Type)
	if err != nil {
		return Printer{}, nil, err
	}
	return p, t, nil
}

func (s *server) indexOf(id string) int {
	for i, p := range s.cfg.Printers {
		if p.ID == id {
			return i
		}
	}
	return -1
}

func isLoopbackHost(h string) bool {
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// isValidZPL requires the payload (trimmed) to be framed by ^XA..^XZ and contain only printable
// ASCII plus standard whitespace, preventing raw-TCP protocol smuggling.
func isValidZPL(zpl string) bool {
	trimmed := strings.TrimSpace(zpl)
	if !strings.HasPrefix(trimmed, "^XA") || !strings.HasSuffix(trimmed, "^XZ") {
		return false
	}
	for i := 0; i < len(trimmed); i++ {
		b := trimmed[i]
		if b == '\n' || b == '\r' || b == '\t' {
			continue
		}
		if b < 0x20 || b > 0x7E {
			return false
		}
	}
	return true
}

func loadConfig(path string) (Config, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		cfg := defaultConfig()
		return cfg, saveConfig(path, cfg)
	}
	if err != nil {
		return Config{}, err
	}
	cfg := defaultConfig()
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, err
	}
	for i, o := range cfg.AllowedOrigins {
		normalized, err := normalizeOrigin(o)
		if err != nil {
			return Config{}, fmt.Errorf("allowed_origins: %w", err)
		}
		cfg.AllowedOrigins[i] = normalized
	}
	if cfg.Printers == nil {
		cfg.Printers = []Printer{}
	}
	return cfg, nil
}

func saveConfig(path string, cfg Config) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func newID() string {
	b := make([]byte, 6)
	_, _ = io.ReadFull(rand.Reader, b)
	return hex.EncodeToString(b)
}

func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := io.ReadFull(rand.Reader, b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func tokenPath(cfgPath string) string {
	return filepath.Join(filepath.Dir(cfgPath), "bridge.token")
}

func readToken(cfgPath string) string {
	data, err := os.ReadFile(tokenPath(cfgPath))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

func writeToken(cfgPath, token string) error {
	path := tokenPath(cfgPath)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(token+"\n"), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func removeToken(cfgPath string) {
	_ = os.Remove(tokenPath(cfgPath))
	_ = os.Remove(panelRedirectPath(cfgPath))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
