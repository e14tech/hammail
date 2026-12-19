// Package rig controls a radio through a small CAT interface.
package rig

import (
	"context"
	"fmt"
	"strings"
)

const (
	ModeNone          = "none"
	ModeRigctld       = "rigctld"
	ModeHamlibManaged = "hamlib-managed"
	ModeXMLRPC        = "xmlrpc"

	DefaultRigctldAddress = "127.0.0.1:4532"
	DefaultXMLRPCAddress  = "http://127.0.0.1:12345"
)

// Controller is a minimal radio control surface used before and during ARDOP.
type Controller interface {
	SetFrequencyHz(ctx context.Context, hz int64) error
	GetFrequencyHz(ctx context.Context) (int64, error)
	SetPTT(ctx context.Context, on bool) error
	Close() error
}

// Open returns a Controller for the given mode and address.
// Mode "none" (or empty) returns a Noop controller. "flrig" is accepted as an
// alias for XML-RPC.
func Open(mode, address string) (Controller, error) {
	switch normalizeMode(mode) {
	case ModeNone:
		return Noop{}, nil
	case ModeRigctld, ModeHamlibManaged:
		if strings.TrimSpace(address) == "" {
			address = DefaultRigctldAddress
		}
		return OpenRigctld(address), nil
	case ModeXMLRPC:
		if strings.TrimSpace(address) == "" {
			address = DefaultXMLRPCAddress
		}
		return OpenXMLRPC(address), nil
	default:
		return nil, fmt.Errorf("unsupported rig mode %q", mode)
	}
}

func normalizeMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", ModeNone, "disabled", "off":
		return ModeNone
	case ModeHamlibManaged, "managed", "managed-hamlib", "managed-rigctld":
		return ModeHamlibManaged
	case ModeRigctld, "hamlib", "hamlib-external", "external-rigctld":
		return ModeRigctld
	case ModeXMLRPC, "flrig":
		return ModeXMLRPC
	default:
		return strings.ToLower(strings.TrimSpace(mode))
	}
}

// Noop is used when rig control is disabled, or when PTT is handled by VOX
// or the ARDOP TNC.
type Noop struct{}

func (Noop) SetFrequencyHz(context.Context, int64) error { return nil }
func (Noop) GetFrequencyHz(context.Context) (int64, error) {
	return 0, nil
}
func (Noop) SetPTT(context.Context, bool) error { return nil }
func (Noop) Close() error                       { return nil }
