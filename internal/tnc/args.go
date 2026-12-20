// Package tnc launches and supervises local TNC helper processes.
package tnc

import (
	"fmt"
	"net"
	"strconv"
	"strings"
)

const (
	DefaultGardopPath    = "gardop"
	DefaultGardopAudio   = "auto"
	DefaultGardopRig     = "none"
	DefaultGardopTXDelay = 100
	DefaultGardopFFTHz   = 12
	DefaultIonLinkPath   = "ionlink"
	DefaultIonLinkBW     = 2300
	GardopRigNone        = "none"
	GardopRigRigctld     = "rigctld"
	GardopRigFlrig       = "flrig"
	GardopRigXMLRPC      = "xmlrpc"
)

// GardopConfig is the managed gardop command line.
type GardopConfig struct {
	Path       string
	Port       int
	Call       string
	Grid       string
	RXDevice   string
	TXDevice   string
	Audio      string
	Rig        string
	RigAddr    string
	TXDelayMs  int
	StatusJSON bool
	StatusAddr string
	FFTHz      float64
}

// IonLinkConfig is the managed ionlink command line.
type IonLinkConfig struct {
	Path      string
	Port      int
	Call      string
	Bandwidth int
	InDev     string
	OutDev    string
	Flags     string
}

// GardopArgs builds gardop CLI arguments matching the real binary flags.
func GardopArgs(cfg GardopConfig) []string {
	cfg = cfg.normalized()
	args := []string{
		"--port", strconv.Itoa(cfg.Port),
		"--call", cfg.Call,
		"--grid", cfg.Grid,
		"--audio", cfg.Audio,
		"--rig", cfg.Rig,
		"--tx-delay-ms", strconv.Itoa(cfg.TXDelayMs),
	}
	if cfg.RXDevice != "" {
		args = append(args, "--rx-device", cfg.RXDevice)
	}
	if cfg.TXDevice != "" {
		args = append(args, "--tx-device", cfg.TXDevice)
	}
	if cfg.RigAddr != "" {
		args = append(args, "--rig-addr", cfg.RigAddr)
	}
	if cfg.StatusJSON {
		args = append(args, "--status-json")
	}
	if cfg.StatusAddr != "" {
		args = append(args, "--status-addr", cfg.StatusAddr)
	}
	if cfg.FFTHz > 0 {
		args = append(args, "--fft-hz", strconv.FormatFloat(cfg.FFTHz, 'f', -1, 64))
	}
	return args
}

// IonLinkArgs builds ionlink CLI arguments plus any extra user flags.
func IonLinkArgs(cfg IonLinkConfig) []string {
	cfg = cfg.normalized()
	args := []string{
		"--port", strconv.Itoa(cfg.Port),
		"--call", cfg.Call,
		"--bw", strconv.Itoa(cfg.Bandwidth),
	}
	if cfg.InDev != "" && !flagPresent(cfg.Flags, "--in-dev") {
		args = append(args, "--in-dev", cfg.InDev)
	}
	if cfg.OutDev != "" && !flagPresent(cfg.Flags, "--out-dev") {
		args = append(args, "--out-dev", cfg.OutDev)
	}
	if extra := strings.Fields(cfg.Flags); len(extra) > 0 {
		args = append(args, extra...)
	}
	return args
}

func (c GardopConfig) normalized() GardopConfig {
	c.Path = strings.TrimSpace(c.Path)
	if c.Path == "" {
		c.Path = DefaultGardopPath
	}
	if c.Port <= 0 {
		c.Port = 8515
	}
	c.Call = strings.ToUpper(strings.TrimSpace(c.Call))
	c.Grid = strings.ToUpper(strings.TrimSpace(c.Grid))
	c.RXDevice = strings.TrimSpace(c.RXDevice)
	c.TXDevice = strings.TrimSpace(c.TXDevice)
	c.Audio = strings.ToLower(strings.TrimSpace(c.Audio))
	if c.Audio == "" {
		c.Audio = DefaultGardopAudio
	}
	c.Rig = normalizeGardopRig(c.Rig)
	c.RigAddr = strings.TrimSpace(c.RigAddr)
	c.StatusAddr = strings.TrimSpace(c.StatusAddr)
	if c.TXDelayMs <= 0 {
		c.TXDelayMs = DefaultGardopTXDelay
	}
	return c
}

func (c IonLinkConfig) normalized() IonLinkConfig {
	c.Path = strings.TrimSpace(c.Path)
	if c.Path == "" {
		c.Path = DefaultIonLinkPath
	}
	if c.Port <= 0 {
		c.Port = 8300
	}
	c.Call = strings.ToUpper(strings.TrimSpace(c.Call))
	if c.Bandwidth != 500 {
		c.Bandwidth = DefaultIonLinkBW
	}
	c.InDev = strings.TrimSpace(c.InDev)
	c.OutDev = strings.TrimSpace(c.OutDev)
	if strings.EqualFold(c.InDev, "default") {
		c.InDev = ""
	}
	if strings.EqualFold(c.OutDev, "default") {
		c.OutDev = ""
	}
	c.Flags = strings.TrimSpace(c.Flags)
	return c
}

func flagPresent(flags, name string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}
	for _, field := range strings.Fields(flags) {
		if field == name || strings.HasPrefix(field, name+"=") {
			return true
		}
	}
	return false
}

func normalizeGardopRig(rig string) string {
	switch strings.ToLower(strings.TrimSpace(rig)) {
	case "", GardopRigNone, "off", "disabled":
		return GardopRigNone
	case GardopRigRigctld, "hamlib":
		return GardopRigRigctld
	case GardopRigFlrig:
		return GardopRigFlrig
	case GardopRigXMLRPC:
		return GardopRigXMLRPC
	default:
		return strings.ToLower(strings.TrimSpace(rig))
	}
}

// PortFromAddr extracts a TCP port from host:port, using fallback when needed.
func PortFromAddr(addr string, fallback int) (int, error) {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return fallback, nil
	}
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		if n, convErr := strconv.Atoi(addr); convErr == nil {
			return n, nil
		}
		return 0, fmt.Errorf("address %q: %w", addr, err)
	}
	n, err := strconv.Atoi(port)
	if err != nil {
		return 0, fmt.Errorf("port %q: %w", port, err)
	}
	return n, nil
}

// LoopbackReadyAddr returns a dial address for waiting on a local TNC port.
func LoopbackReadyAddr(addr string, fallbackPort int) string {
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return net.JoinHostPort("127.0.0.1", strconv.Itoa(fallbackPort))
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return net.JoinHostPort("127.0.0.1", strconv.Itoa(fallbackPort))
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, port)
}
