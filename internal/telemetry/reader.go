package telemetry

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"strings"
	"time"
)

const (
	maxLineBytes     = 1 << 20
	defaultDialWait  = 3 * time.Second
	defaultRetryWait = 150 * time.Millisecond
)

// Handler receives decoded telemetry events.
type Handler func(Event)

// ReadNDJSON scans newline-delimited JSON from r until EOF or ctx cancel.
// Non-JSON log lines are skipped so older gardop stdout banners are harmless.
func ReadNDJSON(ctx context.Context, r io.Reader, handle Handler) error {
	if r == nil {
		return fmt.Errorf("telemetry reader is nil")
	}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), maxLineBytes)
	for sc.Scan() {
		if ctx != nil {
			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
			}
		}
		ev, err := ParseLine(sc.Text())
		if err != nil || ev == nil {
			continue
		}
		if handle != nil {
			handle(*ev)
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	return nil
}

// DialTCP connects to an NDJSON telemetry endpoint and reads until the
// connection closes or ctx is cancelled.
func DialTCP(ctx context.Context, addr string, handle Handler) error {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return fmt.Errorf("telemetry address is empty")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	d := net.Dialer{Timeout: defaultDialWait}
	var conn net.Conn
	var last error
	deadline := time.Now().Add(defaultDialWait)
	for {
		c, err := d.DialContext(ctx, "tcp", addr)
		if err == nil {
			conn = c
			break
		}
		last = err
		if time.Now().After(deadline) {
			return fmt.Errorf("telemetry dial %s: %w", addr, last)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(defaultRetryWait):
		}
	}
	defer conn.Close()

	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-done:
		}
	}()
	err := ReadNDJSON(ctx, conn, handle)
	close(done)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}
