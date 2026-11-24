package main

import "errors"

// Connection types a printer can be configured with.
const (
	ConnNetwork = "network" // raw TCP (port 9100 style) to a printer on the LAN
	ConnSystem  = "system"  // raw job through an OS print queue (USB printers): winspool or CUPS
)

// Transport delivers raw label data over one kind of printer connection.
type Transport interface {
	// Normalize validates p's connection fields and fills their defaults before p is saved.
	Normalize(p *Printer) error
	// Check verifies that the printer can be reached, without printing anything.
	Check(p Printer) error
	// Send writes payload to the printer as raw data.
	Send(p Printer, payload []byte) error
	// Describe returns a short label of the printer's target, for logs.
	Describe(p Printer) string
}

// QueueLister is implemented by transports that can list the printers installed in the OS.
type QueueLister interface {
	Queues() ([]string, error)
}

// Transports maps each connection type to its implementation.
type Transports map[string]Transport

func defaultTransports() Transports {
	return Transports{
		ConnNetwork: networkTransport{},
		ConnSystem:  systemTransport{sp: newSpooler()},
	}
}

// For returns the transport for a connection type; an empty type means network (older configs).
func (t Transports) For(conn string) (Transport, error) {
	if conn == "" {
		conn = ConnNetwork
	}
	if tr, ok := t[conn]; ok {
		return tr, nil
	}
	return nil, errors.New("tipo di collegamento non valido")
}
