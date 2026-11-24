package main

import (
	"errors"
	"testing"
)

type fakeSpooler struct {
	installed []string
	listErr   error
	gotQueue  string
	gotData   []byte
}

func (f *fakeSpooler) queues() ([]string, error) { return f.installed, f.listErr }

func (f *fakeSpooler) write(queue, _ string, data []byte) error {
	f.gotQueue, f.gotData = queue, data
	return nil
}

func TestSystemTransportSendsToInstalledQueue(t *testing.T) {
	sp := &fakeSpooler{installed: []string{"Zebra_ZD421"}}
	tr := systemTransport{sp: sp}
	p := Printer{Type: ConnSystem, Queue: " Zebra_ZD421 ", Host: "10.0.0.1", Port: 9100}
	if err := tr.Normalize(&p); err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	if p.Queue != "Zebra_ZD421" || p.Host != "" || p.Port != 0 {
		t.Fatalf("network fields not cleared or queue not trimmed: %+v", p)
	}
	if err := tr.Send(p, []byte("^XA^XZ")); err != nil {
		t.Fatalf("Send: %v", err)
	}
	if sp.gotQueue != "Zebra_ZD421" || string(sp.gotData) != "^XA^XZ" {
		t.Fatalf("spooler got %q %q", sp.gotQueue, sp.gotData)
	}
}

func TestSystemTransportRejectsUnknownQueue(t *testing.T) {
	sp := &fakeSpooler{installed: []string{"Zebra_ZD421"}}
	tr := systemTransport{sp: sp}
	if err := tr.Send(Printer{Type: ConnSystem, Queue: "Other"}, []byte("^XA^XZ")); err == nil {
		t.Fatal("expected an error for a queue the OS does not report")
	}
	if sp.gotData != nil {
		t.Fatal("data written to an unknown queue")
	}
	if err := tr.Normalize(&Printer{Type: ConnSystem}); err == nil {
		t.Fatal("expected an error for an empty queue")
	}
}

func TestSystemTransportListError(t *testing.T) {
	tr := systemTransport{sp: &fakeSpooler{listErr: errors.New("boom")}}
	if err := tr.Check(Printer{Queue: "Zebra"}); err == nil {
		t.Fatal("expected the listing error to surface")
	}
}

func TestTransportsFor(t *testing.T) {
	ts := Transports{ConnNetwork: networkTransport{}, ConnSystem: systemTransport{sp: &fakeSpooler{}}}
	if tr, err := ts.For(""); err != nil || tr != (networkTransport{}) {
		t.Fatalf("empty type should map to network: %v %v", tr, err)
	}
	if _, err := ts.For("bluetooth"); err == nil {
		t.Fatal("expected an error for an unknown connection type")
	}
}

func TestNetworkTransportNormalize(t *testing.T) {
	p := Printer{Type: ConnNetwork, Host: " 192.168.1.50 ", Queue: "stale"}
	if err := (networkTransport{}).Normalize(&p); err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	if p.Port != 9100 || p.Host != "192.168.1.50" || p.Queue != "" {
		t.Fatalf("unexpected printer: %+v", p)
	}
	if err := (networkTransport{}).Normalize(&Printer{Host: "8.8.8.8"}); err == nil {
		t.Fatal("public addresses must be rejected")
	}
	if err := (networkTransport{}).Normalize(&Printer{Host: "169.254.169.254"}); err == nil {
		t.Fatal("link-local / cloud metadata addresses must be rejected")
	}
	for _, badPort := range []int{22, 80, 443, 6379, 9200} {
		if err := (networkTransport{}).Normalize(&Printer{Host: "192.168.1.50", Port: badPort}); err == nil {
			t.Fatalf("non-printer port %d must be rejected", badPort)
		}
	}
	if err := (networkTransport{}).Normalize(&Printer{Host: "192.168.1.50", Port: 9101}); err != nil {
		t.Fatalf("valid raw printer port 9101 rejected: %v", err)
	}
}

func TestIsValidZPL(t *testing.T) {
	if !isValidZPL("^XA\n^FO10,10^FDTest^FS\n^XZ\n") {
		t.Fatal("valid ZPL rejected")
	}
	for _, bad := range []string{
		"",
		"GET / HTTP/1.1\r\nHost: internal\r\n\r\n^XA^XZ",
		"^XA^FDTest^FS^XZ\nFLUSHALL\r\n",
		"^XA^FD\x00bad^FS^XZ",
		"^XA^FD\x1b[31m^FS^XZ",
	} {
		if isValidZPL(bad) {
			t.Fatalf("invalid/smuggled payload accepted: %q", bad)
		}
	}
}
