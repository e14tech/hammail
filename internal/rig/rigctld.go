package rig

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Rigctld talks to Hamlib's rigctld TCP protocol.
type Rigctld struct {
	addr string

	mu   sync.Mutex
	conn net.Conn
	rd   *bufio.Reader
}

// OpenRigctld returns a client for a rigctld listener. The TCP connection is
// established lazily on the first command.
func OpenRigctld(addr string) *Rigctld {
	return &Rigctld{addr: addr}
}

func (r *Rigctld) SetFrequencyHz(ctx context.Context, hz int64) error {
	if hz <= 0 {
		return fmt.Errorf("frequency must be positive")
	}
	_, err := r.command(ctx, fmt.Sprintf("F %d", hz), false)
	return err
}

func (r *Rigctld) GetFrequencyHz(ctx context.Context) (int64, error) {
	line, err := r.command(ctx, "f", true)
	if err != nil {
		return 0, err
	}
	hz, err := strconv.ParseFloat(strings.TrimSpace(line), 64)
	if err != nil {
		return 0, fmt.Errorf("rigctld frequency %q: %w", line, err)
	}
	return int64(hz + 0.5), nil
}

// GetMode queries the current mode and passband in Hertz.
func (r *Rigctld) GetMode(ctx context.Context) (string, int, error) {
	lines, err := r.commandLines(ctx, "m", 2, true)
	if err != nil {
		return "", 0, err
	}
	mode := strings.TrimSpace(lines[0])
	passband := 0
	if len(lines) > 1 {
		if n, convErr := strconv.Atoi(strings.TrimSpace(lines[1])); convErr == nil {
			passband = n
		}
	}
	return mode, passband, nil
}

func (r *Rigctld) SetPTT(ctx context.Context, on bool) error {
	v := 0
	if on {
		v = 1
	}
	_, err := r.command(ctx, fmt.Sprintf("T %d", v), false)
	return err
}

func (r *Rigctld) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.closeLocked()
}

func (r *Rigctld) command(ctx context.Context, cmd string, wantValue bool) (string, error) {
	lines, err := r.commandLines(ctx, cmd, 1, wantValue)
	if err != nil {
		return "", err
	}
	if !wantValue {
		return "", nil
	}
	return lines[0], nil
}

func (r *Rigctld) commandLines(ctx context.Context, cmd string, n int, wantValue bool) ([]string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if err := r.connectLocked(ctx); err != nil {
		return nil, err
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = r.conn.SetDeadline(deadline)
	} else {
		_ = r.conn.SetDeadline(time.Now().Add(5 * time.Second))
	}

	if _, err := fmt.Fprintf(r.conn, "%s\n", cmd); err != nil {
		_ = r.closeLocked()
		return nil, fmt.Errorf("rigctld write: %w", err)
	}

	if n < 1 {
		n = 1
	}
	lines := make([]string, 0, n)
	for i := 0; i < n; i++ {
		line, err := r.rd.ReadString('\n')
		if err != nil {
			_ = r.closeLocked()
			return nil, fmt.Errorf("rigctld read: %w", err)
		}
		line = strings.TrimSpace(line)
		if !wantValue || strings.HasPrefix(line, "RPRT ") {
			if err := parseRPRT(line); err != nil {
				return nil, err
			}
			if !wantValue {
				return nil, nil
			}
			return nil, fmt.Errorf("rigctld unexpected reply %q", line)
		}
		lines = append(lines, line)
	}
	return lines, nil
}

func (r *Rigctld) connectLocked(ctx context.Context) error {
	if r.conn != nil {
		return nil
	}
	d := net.Dialer{}
	conn, err := d.DialContext(ctx, "tcp", r.addr)
	if err != nil {
		return fmt.Errorf("rigctld dial %s: %w", r.addr, err)
	}
	r.conn = conn
	r.rd = bufio.NewReader(conn)
	return nil
}

func (r *Rigctld) closeLocked() error {
	if r.conn == nil {
		return nil
	}
	err := r.conn.Close()
	r.conn = nil
	r.rd = nil
	return err
}

func parseRPRT(line string) error {
	if !strings.HasPrefix(line, "RPRT ") {
		return fmt.Errorf("rigctld unexpected reply %q", line)
	}
	code, err := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "RPRT ")))
	if err != nil {
		return fmt.Errorf("rigctld reply %q: %w", line, err)
	}
	if code != 0 {
		return fmt.Errorf("rigctld error %d", code)
	}
	return nil
}
