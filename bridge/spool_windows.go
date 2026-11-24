//go:build windows

package main

import (
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// winSpooler submits RAW jobs through the Windows print spooler (winspool.drv).
type winSpooler struct{}

func newSpooler() spooler { return winSpooler{} }

var (
	winspool             = windows.NewLazySystemDLL("winspool.drv")
	procEnumPrinters     = winspool.NewProc("EnumPrintersW")
	procOpenPrinter      = winspool.NewProc("OpenPrinterW")
	procClosePrinter     = winspool.NewProc("ClosePrinter")
	procStartDocPrinter  = winspool.NewProc("StartDocPrinterW")
	procEndDocPrinter    = winspool.NewProc("EndDocPrinter")
	procStartPagePrinter = winspool.NewProc("StartPagePrinter")
	procEndPagePrinter   = winspool.NewProc("EndPagePrinter")
	procWritePrinter     = winspool.NewProc("WritePrinter")
)

const (
	printerEnumLocal       = 0x00000002
	printerEnumConnections = 0x00000004
)

// docInfo1 mirrors DOC_INFO_1W.
type docInfo1 struct {
	docName, outputFile, datatype *uint16
}

// printerInfo4 mirrors PRINTER_INFO_4W.
type printerInfo4 struct {
	printerName, serverName *uint16
	attributes              uint32
}

func (winSpooler) queues() ([]string, error) {
	const flags = printerEnumLocal | printerEnumConnections
	var needed, returned uint32
	// First call sizes the buffer (it fails with ERROR_INSUFFICIENT_BUFFER by design).
	procEnumPrinters.Call(flags, 0, 4, 0, 0, uintptr(unsafe.Pointer(&needed)), uintptr(unsafe.Pointer(&returned)))
	if needed == 0 {
		return []string{}, nil
	}
	buf := make([]byte, needed)
	r, _, err := procEnumPrinters.Call(flags, 0, 4, uintptr(unsafe.Pointer(&buf[0])), uintptr(needed),
		uintptr(unsafe.Pointer(&needed)), uintptr(unsafe.Pointer(&returned)))
	if r == 0 {
		return nil, fmt.Errorf("EnumPrinters: %v", err)
	}
	infos := unsafe.Slice((*printerInfo4)(unsafe.Pointer(&buf[0])), returned)
	qs := make([]string, 0, returned)
	for _, in := range infos {
		qs = append(qs, windows.UTF16PtrToString(in.printerName))
	}
	return qs, nil
}

func (winSpooler) write(queue, job string, data []byte) error {
	if len(data) == 0 {
		return errors.New("lavoro vuoto")
	}
	name, err := windows.UTF16PtrFromString(queue)
	if err != nil {
		return err
	}
	var h windows.Handle
	if r, _, e := procOpenPrinter.Call(uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&h)), 0); r == 0 {
		return fmt.Errorf("OpenPrinter: %v", e)
	}
	defer procClosePrinter.Call(uintptr(h))

	doc := docInfo1{docName: windows.StringToUTF16Ptr(job), datatype: windows.StringToUTF16Ptr("RAW")}
	if r, _, e := procStartDocPrinter.Call(uintptr(h), 1, uintptr(unsafe.Pointer(&doc))); r == 0 {
		return fmt.Errorf("StartDocPrinter: %v (il driver deve accettare dati RAW: usa \"Generic / Text Only\" o un driver ZPL del produttore)", e)
	}
	defer procEndDocPrinter.Call(uintptr(h))
	if r, _, e := procStartPagePrinter.Call(uintptr(h)); r == 0 {
		return fmt.Errorf("StartPagePrinter: %v", e)
	}
	defer procEndPagePrinter.Call(uintptr(h))

	var written uint32
	if r, _, e := procWritePrinter.Call(uintptr(h), uintptr(unsafe.Pointer(&data[0])), uintptr(len(data)),
		uintptr(unsafe.Pointer(&written))); r == 0 {
		return fmt.Errorf("WritePrinter: %v", e)
	}
	if int(written) != len(data) {
		return fmt.Errorf("scritti %d byte su %d", written, len(data))
	}
	return nil
}
