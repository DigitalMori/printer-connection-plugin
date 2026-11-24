package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// The backoffice API: the ZenShop label page calls these endpoints directly from the browser
// (its CSP lists the bridge as a loopback origin). Only the sites in allowed_origins get CORS
// access, and only to list the printers and to print: configuring the bridge stays in its own panel.
//
//   GET  /api/v1/printers -> [{id, name, dpi, type}]
//   POST /api/v1/print    <- {printer, zpl}

// publicPrinter is what a backoffice site may see of a printer (no addresses or queue names).
type publicPrinter struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	DPI  int    `json:"dpi"`
	Type string `json:"type"`
}

func (s *server) originAllowed(origin string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return origin != "" && slices.Contains(s.cfg.AllowedOrigins, origin)
}

// backoffice wraps a handler with the CORS rules of the backoffice API.
func (s *server) backoffice(fn func(http.ResponseWriter, *http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		h := w.Header()
		h.Add("Vary", "Origin")
		if !s.originAllowed(origin) {
			writeJSON(w, http.StatusForbidden, map[string]string{
				"error": fmt.Sprintf("sito non autorizzato (%s): aggiungilo ai siti autorizzati dal pannello del bridge", origin),
			})
			return
		}
		h.Set("Access-Control-Allow-Origin", origin)
		if r.Method == http.MethodOptions { // CORS preflight
			h.Set("Access-Control-Allow-Methods", "GET, POST")
			h.Set("Access-Control-Allow-Headers", "Content-Type")
			h.Set("Access-Control-Allow-Private-Network", "true") // older Chrome Private Network Access
			h.Set("Access-Control-Max-Age", "600")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if r.Method == http.MethodPost {
			ct := strings.ToLower(strings.TrimSpace(strings.Split(r.Header.Get("Content-Type"), ";")[0]))
			if ct != "application/json" {
				writeJSON(w, http.StatusUnsupportedMediaType, map[string]string{"error": "Content-Type deve essere application/json"})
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

func (s *server) handlePublicPrinters(_ http.ResponseWriter, _ *http.Request) (any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]publicPrinter, 0, len(s.cfg.Printers))
	for _, p := range s.cfg.Printers {
		t := p.Type
		if t == "" {
			t = ConnNetwork
		}
		out = append(out, publicPrinter{ID: p.ID, Name: p.Name, DPI: p.DPI, Type: t})
	}
	return map[string]any{"version": version, "printers": out}, nil
}

// ---- allowed sites, edited from the bridge panel (same-origin API) ----

// normalizeOrigin accepts "https://shop.example" (scheme and host, optional port, nothing else).
// Plain HTTP is allowed only for loopback addresses (local development).
func normalizeOrigin(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" ||
		(u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return "", fmt.Errorf("%q non è un indirizzo di sito valido (es. https://www.example.com)", raw)
	}
	if u.Scheme == "http" && !isLoopbackHost(strings.ToLower(u.Hostname())) {
		return "", fmt.Errorf("%q usa HTTP in chiaro: per siti remoti è obbligatorio HTTPS", raw)
	}
	return u.Scheme + "://" + strings.ToLower(u.Host), nil
}

func (s *server) handleSaveOrigins(_ http.ResponseWriter, r *http.Request) (any, error) {
	var req struct {
		Origins []string `json:"origins"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		return nil, errors.New("richiesta non valida")
	}
	origins := []string{}
	for _, raw := range req.Origins {
		o, err := normalizeOrigin(raw)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(origins, o) {
			origins = append(origins, o)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cfg.AllowedOrigins = origins
	if err := saveConfig(s.path, s.cfg); err != nil {
		return nil, err
	}
	log.Printf("allowed sites: %v", origins)
	return origins, nil
}
