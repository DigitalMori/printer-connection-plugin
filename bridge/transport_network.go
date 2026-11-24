package main

import (
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

// networkTransport sends raw data over TCP to a printer on a private LAN address.
type networkTransport struct{}

const (
	minPrinterPort = 9100
	maxPrinterPort = 9199
)

func validPrinterPort(port int) bool {
	return port >= minPrinterPort && port <= maxPrinterPort
}

func (networkTransport) Normalize(p *Printer) error {
	p.Host, p.Queue = strings.TrimSpace(p.Host), ""
	if p.Port == 0 {
		p.Port = minPrinterPort
	}
	if !validPrinterPort(p.Port) {
		return fmt.Errorf("porta non valida (consentite solo %d–%d per stampanti RAW)", minPrinterPort, maxPrinterPort)
	}
	_, err := resolvePrivate(p.Host)
	return err
}

func (networkTransport) Check(p Printer) error {
	conn, err := dialPrinter(p)
	if err != nil {
		return err
	}
	return conn.Close()
}

func (networkTransport) Send(p Printer, payload []byte) error {
	conn, err := dialPrinter(p)
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetWriteDeadline(time.Now().Add(15 * time.Second))
	if _, err := conn.Write(payload); err != nil {
		return fmt.Errorf("invio a %s:%d non riuscito: %v", p.Host, p.Port, err)
	}
	return nil
}

func (networkTransport) Describe(p Printer) string {
	return net.JoinHostPort(p.Host, strconv.Itoa(p.Port))
}

func dialPrinter(p Printer) (net.Conn, error) {
	if !validPrinterPort(p.Port) {
		return nil, fmt.Errorf("porta %d non consentita (solo %d–%d)", p.Port, minPrinterPort, maxPrinterPort)
	}
	ip, err := resolvePrivate(p.Host)
	if err != nil {
		return nil, err
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(ip.String(), strconv.Itoa(p.Port)), 4*time.Second)
	if err != nil {
		return nil, fmt.Errorf("impossibile raggiungere %s:%d: verifica che la stampante sia accesa e in rete (%v)", p.Host, p.Port, err)
	}
	return conn, nil
}

// resolvePrivate resolves host and accepts only private RFC1918/ULA LAN addresses
// (excluding public IPs and link-local 169.254.0.0/16 cloud metadata ranges).
func resolvePrivate(host string) (net.IP, error) {
	if host == "" || len(host) > 253 {
		return nil, errors.New("indirizzo stampante obbligatorio")
	}
	ips, err := net.LookupIP(host)
	if err != nil || len(ips) == 0 {
		return nil, fmt.Errorf("indirizzo %q non risolvibile", host)
	}
	for _, ip := range ips {
		if ip.IsPrivate() {
			return ip, nil
		}
	}
	return nil, fmt.Errorf("%q non è un indirizzo della rete locale", host)
}
