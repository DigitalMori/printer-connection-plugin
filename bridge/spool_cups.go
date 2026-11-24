//go:build !windows

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// cupsSpooler uses the CUPS command-line tools, present on macOS and on Linux desktops.
type cupsSpooler struct{}

func newSpooler() spooler { return cupsSpooler{} }

func (cupsSpooler) queues() ([]string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "lpstat", "-e").Output()
	if errors.Is(err, exec.ErrNotFound) {
		return nil, errors.New("CUPS non è installato (comando lpstat assente)")
	}
	var exitErr *exec.ExitError
	if err != nil && !(errors.As(err, &exitErr) && len(out) == 0) {
		return nil, err
	}
	// lpstat exits non-zero when no printer is installed (or CUPS is stopped): an empty list.
	qs := []string{}
	for _, line := range strings.Split(string(out), "\n") {
		if q := strings.TrimSpace(line); q != "" {
			qs = append(qs, q)
		}
	}
	return qs, nil
}

func (cupsSpooler) write(queue, job string, data []byte) error {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	// -o raw: CUPS hands the ZPL to the printer as-is, without running a driver filter.
	cmd := exec.CommandContext(ctx, "lp", "-d", queue, "-t", job, "-o", "raw")
	cmd.Stdin = bytes.NewReader(data)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return fmt.Errorf("%v: %s", err, msg)
		}
		return err
	}
	return nil
}
