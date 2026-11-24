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

func (networkTransport) Normalize(p *Printer) error {
	p.Host, p.Queue = strings.TrimSpace(p.Host), ""
	if p.Port == 0 {
		p.Port = 9100
	}
	if p.Port < 1 || p.Port > 65535 {
		return errors.New("porta non valida")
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
