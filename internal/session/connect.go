package session

import (
	"strings"

	"github.com/la5nta/wl2k-go/fbb"

	"github.com/e14tech/hammail/internal/config"
)

// ConnectOptions builds the B2F session options used by every outgoing
// HamMail connect path. The UI calls this helper so tests can exercise the
// same calling-station settings without Qt.
func ConnectOptions(cfg config.Config, mailbox fbb.MBoxHandler, dialer Dialer, address, targetCall string, onEvent func(Event)) Options {
	cfg = cfg.Normalize()
	return Options{
		Callsign:   cfg.Callsign,
		Password:   cfg.Password,
		GridSquare: cfg.GridSquare,
		Mailbox:    mailbox,
		Dialer:     dialer,
		Address:    strings.TrimSpace(address),
		TargetCall: strings.TrimSpace(targetCall),
		OnEvent:    onEvent,
	}
}

// TelnetConnectOptions is the Connect (Telnet) path.
func TelnetConnectOptions(cfg config.Config, mailbox fbb.MBoxHandler, onEvent func(Event)) Options {
	cfg = cfg.Normalize()
	return ConnectOptions(cfg, mailbox, TelnetDialer{}, cfg.CMSAddress(), "", onEvent)
}

// ARDOPConnectOptions is the Connect (ARDOP) path after the TNC is dialed.
func ARDOPConnectOptions(cfg config.Config, mailbox fbb.MBoxHandler, dialer Dialer, targetCall string, onEvent func(Event)) Options {
	cfg = cfg.Normalize()
	return ConnectOptions(cfg, mailbox, dialer, cfg.ARDOPAddress, targetCall, onEvent)
}

// IonLinkConnectOptions is the Connect (IonLink) path after the TNC is dialed.
func IonLinkConnectOptions(cfg config.Config, mailbox fbb.MBoxHandler, dialer Dialer, targetCall string, onEvent func(Event)) Options {
	cfg = cfg.Normalize()
	return ConnectOptions(cfg, mailbox, dialer, cfg.IonLinkAddress, targetCall, onEvent)
}
