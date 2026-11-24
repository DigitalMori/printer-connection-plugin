//go:build !windows

package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// IPP/1.1 constants (RFC 8010 / RFC 8011 + CUPS extensions).
const (
	ippOpPrintJob        uint16 = 0x0002
	ippOpCUPSGetPrinters uint16 = 0x4002

	ippStatusMaxOK    uint16 = 0x00FF
	ippStatusNotFound uint16 = 0x0406 // returned by CUPS-Get-Printers when no printers exist

	ippTagOperation byte = 0x01
	ippTagEnd       byte = 0x03
	ippTagPrinter   byte = 0x04

	ippTagName     byte = 0x42
	ippTagKeyword  byte = 0x44
	ippTagURI      byte = 0x45
	ippTagCharset  byte = 0x47
	ippTagLanguage byte = 0x48
	ippTagMimeType byte = 0x49
)

// cupsSpooler talks IPP/1.1 directly to the local CUPS daemon over its Unix domain socket
// (or loopback TCP 127.0.0.1:631). This works natively on Linux, macOS and inside a Flatpak
// sandbox with --socket=cups, without spawning external commands or breaking out of the sandbox.
type cupsSpooler struct {
	endpoint string // optional override for tests: "/path/to.sock" or "127.0.0.1:port"
}

func newSpooler() spooler { return cupsSpooler{} }

func (c cupsSpooler) resolveEndpoint() (network, address string) {
	if c.endpoint != "" {
		if strings.HasPrefix(c.endpoint, "/") {
			return "unix", c.endpoint
		}
		return "tcp", c.endpoint
	}
	if env := strings.TrimSpace(os.Getenv("CUPS_SERVER")); env != "" {
		if strings.HasPrefix(env, "/") {
			return "unix", env
		}
		if host, port, err := net.SplitHostPort(env); err == nil && isLoopbackHost(host) {
			return "tcp", net.JoinHostPort(host, port)
		}
	}
	for _, sock := range []string{"/run/cups/cups.sock", "/var/run/cups/cups.sock", "/private/var/run/cupsd"} {
		if fi, err := os.Stat(sock); err == nil && fi.Mode()&os.ModeSocket != 0 {
			return "unix", sock
		}
	}
	return "tcp", "127.0.0.1:631"
}

func (c cupsSpooler) doIPP(ctx context.Context, path string, payload []byte) (ippResponse, error) {
	network, address := c.resolveEndpoint()
	tr := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 3 * time.Second}).DialContext(ctx, network, address)
		},
	}
	defer tr.CloseIdleConnections()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://localhost"+path, bytes.NewReader(payload))
	if err != nil {
		return ippResponse{}, err
	}
	req.Header.Set("Content-Type", "application/ipp")

	client := &http.Client{
		Transport: tr,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return ippResponse{}, fmt.Errorf("CUPS non raggiungibile (%s): %w", address, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return ippResponse{}, fmt.Errorf("CUPS ha risposto HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return ippResponse{}, err
	}
	return parseIPPResponse(raw)
}

func (c cupsSpooler) queues() ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var buf bytes.Buffer
	writeIPPHeader(&buf, ippOpCUPSGetPrinters, 1)
	buf.WriteByte(ippTagOperation)
	writeIPPAttr(&buf, ippTagCharset, "attributes-charset", "utf-8")
	writeIPPAttr(&buf, ippTagLanguage, "attributes-natural-language", "en")
	writeIPPAttr(&buf, ippTagKeyword, "requested-attributes", "printer-name")
	buf.WriteByte(ippTagEnd)

	res, err := c.doIPP(ctx, "/", buf.Bytes())
	if err != nil {
		return nil, err
	}
	if res.status == ippStatusNotFound {
		return []string{}, nil
	}
	if res.status > ippStatusMaxOK {
		return nil, res.err()
	}
	if res.printers == nil {
		return []string{}, nil
	}
	return res.printers, nil
}

func (c cupsSpooler) write(queue, job string, data []byte) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	user := strings.TrimSpace(os.Getenv("USER"))
	if user == "" {
		user = "printbridge"
	} else if len(user) > 255 {
		user = user[:255]
	}
	escaped := url.PathEscape(queue)

	var buf bytes.Buffer
	writeIPPHeader(&buf, ippOpPrintJob, 1)
	buf.WriteByte(ippTagOperation)
	writeIPPAttr(&buf, ippTagCharset, "attributes-charset", "utf-8")
	writeIPPAttr(&buf, ippTagLanguage, "attributes-natural-language", "en")
	writeIPPAttr(&buf, ippTagURI, "printer-uri", "ipp://localhost/printers/"+escaped)
	writeIPPAttr(&buf, ippTagName, "requesting-user-name", user)
	writeIPPAttr(&buf, ippTagName, "job-name", job)
	// application/vnd.cups-raw: CUPS hands the ZPL to the printer as-is, without running a driver filter.
	writeIPPAttr(&buf, ippTagMimeType, "document-format", "application/vnd.cups-raw")
	buf.WriteByte(ippTagEnd)
	buf.Write(data)

	res, err := c.doIPP(ctx, "/printers/"+escaped, buf.Bytes())
	if err != nil {
		return err
	}
	if res.status > ippStatusMaxOK {
		return res.err()
	}
	return nil
}

func writeIPPHeader(w *bytes.Buffer, op uint16, reqID uint32) {
	w.Write([]byte{0x01, 0x01}) // IPP/1.1
	_ = binary.Write(w, binary.BigEndian, op)
	_ = binary.Write(w, binary.BigEndian, reqID)
}

func writeIPPAttr(w *bytes.Buffer, tag byte, name, value string) {
	w.WriteByte(tag)
	_ = binary.Write(w, binary.BigEndian, uint16(len(name)))
	w.WriteString(name)
	_ = binary.Write(w, binary.BigEndian, uint16(len(value)))
	w.WriteString(value)
}

type ippResponse struct {
	status        uint16
	statusMessage string
	printers      []string
}

func (r ippResponse) err() error {
	if r.statusMessage != "" {
		return fmt.Errorf("errore IPP 0x%04x: %s", r.status, r.statusMessage)
	}
	return fmt.Errorf("errore IPP 0x%04x", r.status)
}

func parseIPPResponse(raw []byte) (ippResponse, error) {
	if len(raw) < 8 {
		return ippResponse{}, errors.New("risposta IPP incompleta")
	}
	res := ippResponse{status: binary.BigEndian.Uint16(raw[2:4])}
	i := 8
	var group byte
	var lastName string
	for i < len(raw) {
		tag := raw[i]
		i++
		if tag == ippTagEnd {
			return res, nil
		}
		if tag < 0x10 {
			group = tag
			lastName = ""
			continue
		}
		if i+2 > len(raw) {
			return ippResponse{}, errors.New("risposta IPP troncata (nome attributo)")
		}
		nameLen := int(binary.BigEndian.Uint16(raw[i : i+2]))
		i += 2
		if i+nameLen+2 > len(raw) {
			return ippResponse{}, errors.New("risposta IPP troncata (lunghezza valore)")
		}
		if nameLen > 0 {
			lastName = string(raw[i : i+nameLen])
		}
		i += nameLen
		valLen := int(binary.BigEndian.Uint16(raw[i : i+2]))
		i += 2
		if i+valLen > len(raw) {
			return ippResponse{}, errors.New("risposta IPP troncata (valore attributo)")
		}
		val := string(raw[i : i+valLen])
		i += valLen

		if group == ippTagPrinter && lastName == "printer-name" && val != "" {
			res.printers = append(res.printers, val)
		} else if group == ippTagOperation && lastName == "status-message" && res.statusMessage == "" {
			res.statusMessage = val
		}
	}
	return ippResponse{}, errors.New("risposta IPP senza terminatore")
}
