//go:build !windows

package main

import (
	"bytes"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func buildIPPResponse(status uint16, msg string, printers ...string) []byte {
	var buf bytes.Buffer
	writeIPPHeader(&buf, status, 1)
	buf.WriteByte(ippTagOperation)
	writeIPPAttr(&buf, ippTagCharset, "attributes-charset", "utf-8")
	writeIPPAttr(&buf, ippTagLanguage, "attributes-natural-language", "en")
	if msg != "" {
		writeIPPAttr(&buf, ippTagName, "status-message", msg)
	}
	for _, p := range printers {
		buf.WriteByte(ippTagPrinter)
		writeIPPAttr(&buf, ippTagName, "printer-name", p)
	}
	buf.WriteByte(ippTagEnd)
	return buf.Bytes()
}

func TestCUPSSpoolerQueuesAndPrintOverUnixSocket(t *testing.T) {
	sock := filepath.Join(t.TempDir(), "cups.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	var gotPath string
	var gotBody []byte
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != "application/ipp" {
			http.Error(w, "bad content-type", http.StatusUnsupportedMediaType)
			return
		}
		raw, _ := io.ReadAll(r.Body)
		op := binary.BigEndian.Uint16(raw[2:4])
		w.Header().Set("Content-Type", "application/ipp")
		switch op {
		case ippOpCUPSGetPrinters:
			_, _ = w.Write(buildIPPResponse(0x0000, "successful-ok", "Zebra_ZD421", "Bixolon_XD3"))
		case ippOpPrintJob:
			gotPath = r.URL.Path
			gotBody = raw
			_, _ = w.Write(buildIPPResponse(0x0000, "successful-ok"))
		default:
			_, _ = w.Write(buildIPPResponse(0x0501, "operation-not-supported"))
		}
	})}
	go srv.Serve(ln)
	t.Cleanup(func() { _ = srv.Close() })

	sp := cupsSpooler{endpoint: sock}
	qs, err := sp.queues()
	if err != nil {
		t.Fatalf("queues: %v", err)
	}
	if !slices.Equal(qs, []string{"Zebra_ZD421", "Bixolon_XD3"}) {
		t.Fatalf("got queues %v", qs)
	}

	zpl := []byte("^XA^FO10,10^FDTEST^FS^XZ\n")
	if err := sp.write("Zebra_ZD421", "ZenShop etichette", zpl); err != nil {
		t.Fatalf("write: %v", err)
	}
	if gotPath != "/printers/Zebra_ZD421" {
		t.Fatalf("unexpected path %q", gotPath)
	}
	if !bytes.Contains(gotBody, []byte("application/vnd.cups-raw")) {
		t.Fatal("Print-Job must request application/vnd.cups-raw")
	}
	if !bytes.HasSuffix(gotBody, zpl) {
		t.Fatalf("Print-Job payload missing ZPL suffix")
	}
}

func TestCUPSSpoolerEmptyAndErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		op := binary.BigEndian.Uint16(raw[2:4])
		w.Header().Set("Content-Type", "application/ipp")
		if op == ippOpCUPSGetPrinters {
			_, _ = w.Write(buildIPPResponse(ippStatusNotFound, "No destinations added."))
			return
		}
		_, _ = w.Write(buildIPPResponse(0x0406, "printer does not exist"))
	}))
	t.Cleanup(srv.Close)

	sp := cupsSpooler{endpoint: strings.TrimPrefix(srv.URL, "http://")}
	qs, err := sp.queues()
	if err != nil || len(qs) != 0 {
		t.Fatalf("expected empty list on IPP not-found, got %v %v", qs, err)
	}
	err = sp.write("Missing", "job", []byte("^XA^XZ"))
	if err == nil || !strings.Contains(err.Error(), "printer does not exist") {
		t.Fatalf("expected IPP error message, got %v", err)
	}
}
