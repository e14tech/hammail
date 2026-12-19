package rig

import (
	"fmt"
	"strconv"
	"strings"
)

const (
	DefaultRigctldPath = "rigctld"
	DefaultRigctldPort = 4532
	DefaultPTTMethod   = "cat"
	PTTMethodCAT       = "cat"
	PTTMethodRTS       = "rts"
	PTTMethodDTR       = "dtr"
	PTTMethodNone      = "none"
)

// ManagedConfig is the fldigi-style local rigctld launch configuration.
type ManagedConfig struct {
	Path      string
	Model     int
	Device    string
	Baud      string
	PTTMethod string
	PTTPort   string
	Port      int
	ExtraArgs string
}

// RigctldArgs builds rigctld CLI arguments without invoking a shell.
func RigctldArgs(cfg ManagedConfig) []string {
	cfg = cfg.normalized()
	args := []string{
		"-m", strconv.Itoa(cfg.Model),
		"-t", strconv.Itoa(cfg.Port),
		"-T", "127.0.0.1",
	}
	if cfg.Device != "" {
		args = append(args, "-r", cfg.Device)
	}
	if baud := serialBaud(cfg.Baud); baud != "" {
		args = append(args, "-s", baud)
	}
	args = append(args, "-P", hamlibPTTType(cfg.PTTMethod))
	if pttPort := strings.TrimSpace(cfg.PTTPort); pttPort != "" && pttPort != cfg.Device {
		args = append(args, "-p", pttPort)
	}
	if extra := strings.Fields(cfg.ExtraArgs); len(extra) > 0 {
		args = append(args, extra...)
	}
	return args
}

// ListenAddr is the loopback host:port of a managed rigctld.
func (c ManagedConfig) ListenAddr() string {
	c = c.normalized()
	return fmt.Sprintf("127.0.0.1:%d", c.Port)
}

func (c ManagedConfig) normalized() ManagedConfig {
	c.Path = strings.TrimSpace(c.Path)
	if c.Path == "" {
		c.Path = DefaultRigctldPath
	}
	c.Device = strings.TrimSpace(c.Device)
	c.Baud = strings.TrimSpace(c.Baud)
	c.PTTMethod = normalizePTTMethod(c.PTTMethod)
	c.PTTPort = strings.TrimSpace(c.PTTPort)
	if c.Port <= 0 {
		c.Port = DefaultRigctldPort
	}
	c.ExtraArgs = strings.TrimSpace(c.ExtraArgs)
	return c
}

func serialBaud(baud string) string {
	baud = strings.TrimSpace(baud)
	if baud == "" || strings.EqualFold(baud, "default") {
		return ""
	}
	return baud
}

func normalizePTTMethod(method string) string {
	switch strings.ToLower(strings.TrimSpace(method)) {
	case "", PTTMethodCAT, "rig", "cat (rig)", "cat(rig)":
		return PTTMethodCAT
	case PTTMethodRTS:
		return PTTMethodRTS
	case PTTMethodDTR:
		return PTTMethodDTR
	case PTTMethodNone, "off", "disabled":
		return PTTMethodNone
	default:
		return strings.ToLower(strings.TrimSpace(method))
	}
}

func hamlibPTTType(method string) string {
	switch normalizePTTMethod(method) {
	case PTTMethodRTS:
		return "RTS"
	case PTTMethodDTR:
		return "DTR"
	case PTTMethodNone:
		return "NONE"
	default:
		return "RIG"
	}
}
