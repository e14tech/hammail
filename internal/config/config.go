// Package config loads and saves HamMail settings.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/la5nta/wl2k-go/transport/telnet"
)

const (
	appDirName    = "hammail"
	configFile    = "config.json"
	mailboxDir    = "mailbox"
	configPerm    = 0o600
	configDirPerm = 0o700
)

// Config holds the operator settings used by the mailbox and CMS session.
type Config struct {
	Callsign      string `json:"callsign"`
	Password      string `json:"password"`
	GridSquare    string `json:"grid_square"`
	MailboxDir    string `json:"mailbox_dir"`
	TelnetAddress string `json:"telnet_address,omitempty"`
}

// Dir returns the HamMail configuration directory.
func Dir() (string, error) {
	root, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("user config dir: %w", err)
	}
	return filepath.Join(root, appDirName), nil
}

// Path returns the JSON config file path.
func Path() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, configFile), nil
}

// DefaultMailboxDir returns the default Winlink mailbox directory.
func DefaultMailboxDir() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, mailboxDir), nil
}

// Default returns a Config populated with directory defaults.
func Default() (Config, error) {
	mbox, err := DefaultMailboxDir()
	if err != nil {
		return Config{}, err
	}
	return Config{MailboxDir: mbox}, nil
}

// Load reads the config file. A missing file yields Default().
func Load() (Config, error) {
	path, err := Path()
	if err != nil {
		return Config{}, err
	}
	return LoadFrom(path)
}

// LoadFrom reads a config file from path. A missing file yields Default().
func LoadFrom(path string) (Config, error) {
	cfg, err := Default()
	if err != nil {
		return Config{}, err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return Config{}, fmt.Errorf("read config: %w", err)
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return Config{}, fmt.Errorf("parse config: %w", err)
	}
	return cfg.Normalize(), nil
}

// Save writes the config to the default path with mode 0600.
func (c Config) Save() error {
	path, err := Path()
	if err != nil {
		return err
	}
	return c.SaveTo(path)
}

// SaveTo writes the config to path with mode 0600.
func (c Config) SaveTo(path string) error {
	c = c.Normalize()
	if err := os.MkdirAll(filepath.Dir(path), configDirPerm); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return fmt.Errorf("encode config: %w", err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, configPerm); err != nil {
		return fmt.Errorf("write config: %w", err)
	}
	if err := os.Chmod(path, configPerm); err != nil {
		return fmt.Errorf("chmod config: %w", err)
	}
	return nil
}

// Normalize trims fields, uppercases the callsign and grid square, and fills
// an empty mailbox directory with the default path.
func (c Config) Normalize() Config {
	c.Callsign = strings.ToUpper(strings.TrimSpace(c.Callsign))
	c.Password = strings.TrimSpace(c.Password)
	c.GridSquare = strings.ToUpper(strings.TrimSpace(c.GridSquare))
	c.MailboxDir = strings.TrimSpace(c.MailboxDir)
	c.TelnetAddress = strings.TrimSpace(c.TelnetAddress)
	if c.MailboxDir == "" {
		if mbox, err := DefaultMailboxDir(); err == nil {
			c.MailboxDir = mbox
		}
	}
	return c
}

// CMSAddress returns the Telnet CMS host:port to dial.
func (c Config) CMSAddress() string {
	if addr := strings.TrimSpace(c.TelnetAddress); addr != "" {
		return addr
	}
	return telnet.CMSAddress
}

// MissingConnectFields returns the names of fields required before a CMS connect.
func (c Config) MissingConnectFields() []string {
	c = c.Normalize()
	var missing []string
	if c.Callsign == "" {
		missing = append(missing, "callsign")
	}
	if c.Password == "" {
		missing = append(missing, "password")
	}
	return missing
}

// ValidateForConnect reports whether callsign and password are present.
func (c Config) ValidateForConnect() error {
	missing := c.MissingConnectFields()
	if len(missing) == 0 {
		return c.validateOptional()
	}
	return fmt.Errorf("missing %s", strings.Join(missing, " and "))
}

// Validate checks optional fields that should be well-formed when set.
func (c Config) Validate() error {
	c = c.Normalize()
	if c.Callsign != "" && !validCallsign(c.Callsign) {
		return fmt.Errorf("invalid callsign %q", c.Callsign)
	}
	return c.validateOptional()
}

func (c Config) validateOptional() error {
	if c.GridSquare != "" && !ValidGridSquare(c.GridSquare) {
		return fmt.Errorf("invalid grid square %q", c.GridSquare)
	}
	return nil
}

func validCallsign(call string) bool {
	if len(call) < 3 || len(call) > 10 {
		return false
	}
	for _, r := range call {
		if r == '-' {
			continue
		}
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

// ValidGridSquare reports whether s is a 4-, 6-, or 8-character Maidenhead locator.
func ValidGridSquare(s string) bool {
	s = strings.ToUpper(strings.TrimSpace(s))
	n := len(s)
	if n != 4 && n != 6 && n != 8 {
		return false
	}
	for i, r := range s {
		switch {
		case i < 2:
			if r < 'A' || r > 'R' {
				return false
			}
		case i < 4:
			if r < '0' || r > '9' {
				return false
			}
		case i < 6:
			if r < 'A' || r > 'X' {
				return false
			}
		default:
			if r < '0' || r > '9' {
				return false
			}
		}
	}
	return true
}
