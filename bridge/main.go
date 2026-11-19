// ZenShop print bridge: forwards ZPL/BPL-Z jobs from the backoffice to label printers on the LAN.
//
// The bridge listens on loopback only. The backoffice never calls it directly (its CSP forbids it):
// it opens the bridge page in a popup and talks to it with postMessage; that page, served from the
// bridge's own origin, then calls the local API. The API accepts same-origin requests only and
// sends data only to printers saved in the configuration, on private network addresses.
package main

import (
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

var version = "dev"

//go:embed web
var webFS embed.FS

const maxJobBytes = 512 * 1024

type Printer struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Host string `json:"host"`
	Port int    `json:"port"`
	DPI  int    `json:"dpi"`
}

type Config struct {
	Listen         string    `json:"listen"`
	AllowedOrigins []string  `json:"allowed_origins"`
	Printers       []Printer `json:"printers"`
}

func defaultConfig() Config {
	return Config{
		Listen:         "127.0.0.1:9180",
		AllowedOrigins: []string{"https://www.gpmotoshop.com", "https://gpmotoshop.com"},
		Printers:       []Printer{},
	}
}

type server struct {
	mu        sync.Mutex
	cfg       Config
	path      string
	selfHosts map[string]bool // accepted Host headers (anti DNS rebinding)
}

func main() {
	defaultPath := ""
	if dir, err := os.UserConfigDir(); err == nil {
		defaultPath = filepath.Join(dir, "zenshop-printbridge", "config.json")
	}
	cfgPath := flag.String("config", defaultPath, "configuration file (created on first run)")
	showVersion := flag.Bool("version", false, "print the version and exit")
	flag.Parse()
	if *showVersion {
		fmt.Println(version)
		return
	}
	if *cfgPath == "" {
		log.Fatal("no configuration path: pass -config")
	}

	cfg, err := loadConfig(*cfgPath)
	if err != nil {
		log.Fatalf("config %s: %v", *cfgPath, err)
	}
	host, port, err := net.SplitHostPort(cfg.Listen)
	if err != nil {
		log.Fatalf("listen %q: %v", cfg.Listen, err)
	}
	if !isLoopbackHost(host) {
		log.Fatalf("listen %q: only loopback addresses are allowed (127.0.0.1, ::1, localhost)", cfg.Listen)
	}

	s := &server{cfg: cfg, path: *cfgPath, selfHosts: map[string]bool{
		"127.0.0.1:" + port: true, "localhost:" + port: true, "[::1]:" + port: true,
	}}

	mux := http.NewServeMux()
	static, _ := fs.Sub(webFS, "web")
	mux.Handle("GET /", http.FileServer(http.FS(static)))
	mux.HandleFunc("GET /api/config", s.api(s.handleConfig))
	mux.HandleFunc("POST /api/printers", s.api(s.handleSavePrinter))
	mux.HandleFunc("DELETE /api/printers/{id}", s.api(s.handleDeletePrinter))
	mux.HandleFunc("POST /api/test", s.api(s.handleTest))
	mux.HandleFunc("POST /api/print", s.api(s.handlePrint))

	srv := &http.Server{
		Addr:              cfg.Listen,
		Handler:           s.guard(mux),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
	}
	log.Printf("ZenShop print bridge %s on http://%s (config: %s)", version, cfg.Listen, *cfgPath)
	log.Fatal(srv.ListenAndServe())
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

// api accepts only same-origin calls from the bridge page: the custom header forces a CORS
// preflight for any other origin, and the bridge never answers preflights.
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
		r.Body = http.MaxBytesReader(w, r.Body, maxJobBytes+4096)
		out, err := fn(w, r)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, out)
	}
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
	p.Name, p.Host = strings.TrimSpace(p.Name), strings.TrimSpace(p.Host)
	if p.Port == 0 {
		p.Port = 9100
	}
	if p.DPI == 0 {
		p.DPI = 203
	}
	if p.Name == "" || len(p.Name) > 60 {
		return nil, errors.New("nome stampante obbligatorio (max 60 caratteri)")
	}
	if p.Port < 1 || p.Port > 65535 {
		return nil, errors.New("porta non valida")
	}
	if p.DPI != 203 && p.DPI != 300 && p.DPI != 600 {
		return nil, errors.New("risoluzione non valida (203, 300 o 600 dpi)")
	}
	if _, err := resolvePrivate(p.Host); err != nil {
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

type jobRequest struct {
	Printer string `json:"printer"`
	ZPL     string `json:"zpl"`
}

func (s *server) handleTest(_ http.ResponseWriter, r *http.Request) (any, error) {
	var req jobRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return nil, errors.New("richiesta non valida")
	}
	p, err := s.printer(req.Printer)
	if err != nil {
		return nil, err
	}
	return map[string]bool{"ok": true}, send(p, nil)
}

func (s *server) handlePrint(_ http.ResponseWriter, r *http.Request) (any, error) {
	var req jobRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return nil, errors.New("richiesta non valida")
	}
	if req.ZPL == "" || len(req.ZPL) > maxJobBytes {
		return nil, errors.New("lavoro di stampa vuoto o troppo grande")
	}
	if !strings.Contains(req.ZPL, "^XA") || !strings.Contains(req.ZPL, "^XZ") {
		return nil, errors.New("il lavoro non è ZPL/BPL-Z valido")
	}
	p, err := s.printer(req.Printer)
	if err != nil {
		return nil, err
	}
	if err := send(p, []byte(req.ZPL)); err != nil {
		return nil, err
	}
	log.Printf("job sent to %s (%s:%d), %d bytes", p.Name, p.Host, p.Port, len(req.ZPL))
	return map[string]bool{"ok": true}, nil
}

func (s *server) printer(id string) (Printer, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if i := s.indexOf(id); i >= 0 {
		return s.cfg.Printers[i], nil
	}
	return Printer{}, errors.New("stampante non configurata nel bridge")
}

func (s *server) indexOf(id string) int {
	for i, p := range s.cfg.Printers {
		if p.ID == id {
			return i
		}
	}
	return -1
}

// send opens a raw TCP connection (port 9100 style) and writes the payload; nil only tests the link.
func send(p Printer, payload []byte) error {
	ip, err := resolvePrivate(p.Host)
	if err != nil {
		return err
	}
	addr := net.JoinHostPort(ip.String(), strconv.Itoa(p.Port))
	conn, err := net.DialTimeout("tcp", addr, 4*time.Second)
	if err != nil {
		return fmt.Errorf("impossibile raggiungere %s:%d: verifica che la stampante sia accesa e in rete (%v)", p.Host, p.Port, err)
	}
	defer conn.Close()
	if payload == nil {
		return nil
	}
	_ = conn.SetWriteDeadline(time.Now().Add(15 * time.Second))
	if _, err := conn.Write(payload); err != nil {
		return fmt.Errorf("invio a %s:%d non riuscito: %v", p.Host, p.Port, err)
	}
	return nil
}

// resolvePrivate resolves host and accepts only LAN addresses, so the bridge cannot reach the internet.
func resolvePrivate(host string) (net.IP, error) {
	if host == "" || len(host) > 253 {
		return nil, errors.New("indirizzo stampante obbligatorio")
	}
	ips, err := net.LookupIP(host)
	if err != nil || len(ips) == 0 {
		return nil, fmt.Errorf("indirizzo %q non risolvibile", host)
	}
	for _, ip := range ips {
		if ip.IsPrivate() || ip.IsLinkLocalUnicast() {
			return ip, nil
		}
	}
	return nil, fmt.Errorf("%q non è un indirizzo della rete locale", host)
}

func isLoopbackHost(h string) bool {
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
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
	for _, o := range cfg.AllowedOrigins {
		if u, err := url.Parse(o); err != nil || u.Scheme == "" || u.Host == "" || u.Path != "" {
			return Config{}, fmt.Errorf("allowed_origins: %q non è un origin (es. https://www.example.com)", o)
		}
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

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
