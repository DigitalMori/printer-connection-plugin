package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

const jobName = "ZenShop etichette"

// spooler is the OS print system: winspool on Windows, CUPS on macOS and Linux.
type spooler interface {
	// queues lists the names of the installed printers.
	queues() ([]string, error)
	// write submits data as one raw job (no driver rendering) to the named queue.
	write(queue, job string, data []byte) error
}

// systemTransport prints through an OS print queue: this is how USB label printers are reached.
type systemTransport struct{ sp spooler }

func (t systemTransport) Queues() ([]string, error) {
	qs, err := t.sp.queues()
	if err != nil {
		return nil, fmt.Errorf("impossibile leggere le stampanti di sistema: %v", err)
	}
	return qs, nil
}

func (t systemTransport) Normalize(p *Printer) error {
	p.Queue, p.Host, p.Port = strings.TrimSpace(p.Queue), "", 0
	if p.Queue == "" {
		return errors.New("scegli una stampante di sistema")
	}
	return t.Check(*p)
}

// Check accepts only queues the OS reports, so a job can never target an arbitrary name.
func (t systemTransport) Check(p Printer) error {
	qs, err := t.Queues()
	if err != nil {
		return err
	}
	if !slices.Contains(qs, p.Queue) {
		return fmt.Errorf("stampante di sistema «%s» non trovata: verifica che sia collegata e installata", p.Queue)
	}
	return nil
}

func (t systemTransport) Send(p Printer, payload []byte) error {
	if err := t.Check(p); err != nil {
		return err
	}
	if err := t.sp.write(p.Queue, jobName, payload); err != nil {
		return fmt.Errorf("invio a «%s» non riuscito: %v", p.Queue, err)
	}
	return nil
}

func (systemTransport) Describe(p Printer) string { return "coda " + p.Queue }
