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
)

const (
	appDirName     = "hammail"
	configFile     = "config.json"
	mailboxDir     = "mailbox"
	rmsCacheFile   = "rmslist.json"
	solarCacheFile = "solar.json"
	configPerm     = 0o600
	configDirPerm  = 0o700

	// DefaultCMSAddress is Winlink's development/test CMS Telnet endpoint.
	// Production CMS (server.winlink.org) is used after HamMail is registered.
	DefaultCMSAddress = "cms-z.winlink.org:8772"

	DefaultARDOPAddress   = "127.0.0.1:8515"
	DefaultARDOPBandwidth = "2000MAX"
	DefaultRigctldAddress = "127.0.0.1:4532"
	DefaultXMLRPCAddress  = "http://127.0.0.1:12345"

	DefaultIonLinkAddress   = "127.0.0.1:8300"
	DefaultIonLinkBandwidth = "2300"
	DefaultGardopPath       = "gardop"
	DefaultGardopAudio      = "auto"
	DefaultGardopRig        = "none"
	DefaultGardopTXDelayMs  = 100
	DefaultIonLinkPath      = "ionlink"

	RigModeNone    = "none"
	RigModeRigctld = "rigctld"
	RigModeXMLRPC  = "xmlrpc"

	PropEngineBuiltin = "builtin"
	PropEngineVOACAP  = "voacapl"

	ARDOPModeExternal = "external"
	ARDOPModeGardop   = "gardop"

	TransportTelnet  = "telnet"
	TransportARDOP   = "ardop"
	TransportGardop  = "gardop"
	TransportIonLink = "ionlink"
)

// ARDOPBandwidths is the set of ARQ bandwidths offered in Settings.
var ARDOPBandwidths = []string{"200MAX", "500MAX", "1000MAX", "2000MAX"}

// IonLinkBandwidths is the set of IonLink bandwidths offered in Settings.
var IonLinkBandwidths = []string{"500", "2300"}

// GardopAudioBackends is the set of gardop --audio values.
var GardopAudioBackends = []string{"auto", "malgo", "nosound", "wav"}

// GardopRigModes is the set of gardop --rig values.
var GardopRigModes = []string{"none", "rigctld", "flrig", "xmlrpc"}

// Config holds the operator settings used by the mailbox and sessions.
type Config struct {
	Callsign      string `json:"callsign"`
	Password      string `json:"password"`
	GridSquare    string `json:"grid_square"`
	MailboxDir    string `json:"mailbox_dir"`
	TelnetAddress string `json:"telnet_address,omitempty"`

	ARDOPAddress   string `json:"ardop_address,omitempty"`
	ARDOPBandwidth string `json:"ardop_bandwidth,omitempty"`
	ARDOPCWID      bool   `json:"ardop_cwid,omitempty"`
	ARDOPMode      string `json:"ardop_mode,omitempty"`

	GardopPath      string `json:"gardop_path,omitempty"`
	GardopAudio     string `json:"gardop_audio,omitempty"`
	GardopRXDevice  string `json:"gardop_rx_device,omitempty"`
	GardopTXDevice  string `json:"gardop_tx_device,omitempty"`
	GardopRig       string `json:"gardop_rig,omitempty"`
	GardopRigAddr   string `json:"gardop_rig_addr,omitempty"`
	GardopTXDelayMs int    `json:"gardop_tx_delay_ms,omitempty"`

	IonLinkAddress   string `json:"ionlink_address,omitempty"`
	IonLinkBandwidth string `json:"ionlink_bandwidth,omitempty"`
	IonLinkManaged   bool   `json:"ionlink_managed,omitempty"`
	IonLinkPath      string `json:"ionlink_path,omitempty"`
	IonLinkFlags     string `json:"ionlink_flags,omitempty"`

	RigMode    string `json:"rig_mode,omitempty"`
	RigAddress string `json:"rig_address,omitempty"`
	RigPTT     bool   `json:"rig_ptt,omitempty"`

	PropEngine string `json:"prop_engine,omitempty"`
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

// RMSCachePath returns the local RMS gateway list cache path.
func RMSCachePath() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, rmsCacheFile), nil
}

// SolarCachePath returns the local NOAA solar flux / Kp cache path.
func SolarCachePath() (string, error) {
	dir, err := Dir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, solarCacheFile), nil
}

// Default returns a Config populated with directory and transport defaults.
func Default() (Config, error) {
	mbox, err := DefaultMailboxDir()
	if err != nil {
		return Config{}, err
	}
	return Config{
		MailboxDir:       mbox,
		ARDOPAddress:     DefaultARDOPAddress,
		ARDOPBandwidth:   DefaultARDOPBandwidth,
		ARDOPMode:        ARDOPModeExternal,
		GardopPath:       DefaultGardopPath,
		GardopAudio:      DefaultGardopAudio,
		GardopRig:        DefaultGardopRig,
		GardopTXDelayMs:  DefaultGardopTXDelayMs,
		IonLinkAddress:   DefaultIonLinkAddress,
		IonLinkBandwidth: DefaultIonLinkBandwidth,
		IonLinkPath:      DefaultIonLinkPath,
		RigMode:          RigModeNone,
		PropEngine:       PropEngineBuiltin,
	}.Normalize(), nil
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
// empty transport defaults. An existing Telnet address is preserved.
func (c Config) Normalize() Config {
	c.Callsign = strings.ToUpper(strings.TrimSpace(c.Callsign))
	c.Password = strings.TrimSpace(c.Password)
	c.GridSquare = strings.ToUpper(strings.TrimSpace(c.GridSquare))
	c.MailboxDir = strings.TrimSpace(c.MailboxDir)
	c.TelnetAddress = strings.TrimSpace(c.TelnetAddress)
	c.ARDOPAddress = strings.TrimSpace(c.ARDOPAddress)
	c.ARDOPBandwidth = strings.ToUpper(strings.TrimSpace(c.ARDOPBandwidth))
	c.ARDOPMode = normalizeARDOPMode(c.ARDOPMode)
	c.GardopPath = strings.TrimSpace(c.GardopPath)
	c.GardopAudio = normalizeGardopAudio(c.GardopAudio)
	c.GardopRXDevice = strings.TrimSpace(c.GardopRXDevice)
	c.GardopTXDevice = strings.TrimSpace(c.GardopTXDevice)
	c.GardopRig = normalizeGardopRig(c.GardopRig)
	c.GardopRigAddr = strings.TrimSpace(c.GardopRigAddr)
	c.IonLinkAddress = strings.TrimSpace(c.IonLinkAddress)
	c.IonLinkBandwidth = normalizeIonLinkBandwidth(c.IonLinkBandwidth)
	c.IonLinkPath = strings.TrimSpace(c.IonLinkPath)
	c.IonLinkFlags = strings.TrimSpace(c.IonLinkFlags)
	c.RigMode = normalizeRigMode(c.RigMode)
	c.RigAddress = strings.TrimSpace(c.RigAddress)
	c.PropEngine = normalizePropEngine(c.PropEngine)
	if c.MailboxDir == "" {
		if mbox, err := DefaultMailboxDir(); err == nil {
			c.MailboxDir = mbox
		}
	}
	if c.ARDOPAddress == "" {
		c.ARDOPAddress = DefaultARDOPAddress
	}
	if c.ARDOPBandwidth == "" {
		c.ARDOPBandwidth = DefaultARDOPBandwidth
	}
	if c.ARDOPMode == "" {
		c.ARDOPMode = ARDOPModeExternal
	}
	if c.GardopPath == "" {
		c.GardopPath = DefaultGardopPath
	}
	if c.GardopAudio == "" {
		c.GardopAudio = DefaultGardopAudio
	}
	if c.GardopRig == "" {
		c.GardopRig = DefaultGardopRig
	}
	if c.GardopTXDelayMs <= 0 {
		c.GardopTXDelayMs = DefaultGardopTXDelayMs
	}
	if c.IonLinkAddress == "" {
		c.IonLinkAddress = DefaultIonLinkAddress
	}
	if c.IonLinkBandwidth == "" {
		c.IonLinkBandwidth = DefaultIonLinkBandwidth
	}
	if c.IonLinkPath == "" {
		c.IonLinkPath = DefaultIonLinkPath
	}
	if c.RigAddress == "" {
		c.RigAddress = defaultRigAddress(c.RigMode)
	}
	if c.PropEngine == "" {
		c.PropEngine = PropEngineBuiltin
	}
	return c
}

func normalizePropEngine(engine string) string {
	switch strings.ToLower(strings.TrimSpace(engine)) {
	case "", PropEngineBuiltin, "go", "built-in", "builtin-go":
		return PropEngineBuiltin
	case PropEngineVOACAP, "voacap":
		return PropEngineVOACAP
	default:
		return strings.ToLower(strings.TrimSpace(engine))
	}
}

func normalizeRigMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", RigModeNone, "disabled", "off":
		return RigModeNone
	case RigModeRigctld, "hamlib":
		return RigModeRigctld
	case RigModeXMLRPC, "flrig":
		return RigModeXMLRPC
	default:
		return strings.ToLower(strings.TrimSpace(mode))
	}
}

func defaultRigAddress(mode string) string {
	switch mode {
	case RigModeXMLRPC:
		return DefaultXMLRPCAddress
	case RigModeRigctld:
		return DefaultRigctldAddress
	default:
		return ""
	}
}

// CMSAddress returns the Telnet CMS host:port to dial.
// A saved Telnet address is used as-is; otherwise DefaultCMSAddress is returned.
func (c Config) CMSAddress() string {
	if addr := strings.TrimSpace(c.TelnetAddress); addr != "" {
		return addr
	}
	return DefaultCMSAddress
}

// RigEnabled reports whether CAT/rig control is configured.
func (c Config) RigEnabled() bool {
	c = c.Normalize()
	return c.RigMode == RigModeRigctld || c.RigMode == RigModeXMLRPC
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
	if err := c.validateOptional(); err != nil {
		return err
	}
	if c.ARDOPBandwidth != "" && !validARDOPBandwidth(c.ARDOPBandwidth) {
		return fmt.Errorf("invalid ARDOP bandwidth %q", c.ARDOPBandwidth)
	}
	switch c.ARDOPMode {
	case ARDOPModeExternal, ARDOPModeGardop:
	default:
		return fmt.Errorf("invalid ARDOP mode %q", c.ARDOPMode)
	}
	if c.IonLinkBandwidth != "" && !validIonLinkBandwidth(c.IonLinkBandwidth) {
		return fmt.Errorf("invalid IonLink bandwidth %q", c.IonLinkBandwidth)
	}
	switch c.GardopAudio {
	case "auto", "malgo", "nosound", "wav":
	default:
		return fmt.Errorf("invalid gardop audio backend %q", c.GardopAudio)
	}
	switch c.GardopRig {
	case "none", "rigctld", "flrig", "xmlrpc":
	default:
		return fmt.Errorf("invalid gardop rig mode %q", c.GardopRig)
	}
	switch c.RigMode {
	case RigModeNone, RigModeRigctld, RigModeXMLRPC:
	default:
		return fmt.Errorf("invalid rig mode %q", c.RigMode)
	}
	switch c.PropEngine {
	case PropEngineBuiltin, PropEngineVOACAP:
	default:
		return fmt.Errorf("invalid propagation engine %q", c.PropEngine)
	}
	return nil
}

func (c Config) validateOptional() error {
	if c.GridSquare != "" && !ValidGridSquare(c.GridSquare) {
		return fmt.Errorf("invalid grid square %q", c.GridSquare)
	}
	return nil
}

func validARDOPBandwidth(bw string) bool {
	for _, allowed := range ARDOPBandwidths {
		if bw == allowed {
			return true
		}
	}
	return false
}

func validIonLinkBandwidth(bw string) bool {
	for _, allowed := range IonLinkBandwidths {
		if bw == allowed {
			return true
		}
	}
	return false
}

func normalizeARDOPMode(mode string) string {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", ARDOPModeExternal, "tnc", "ardop":
		return ARDOPModeExternal
	case ARDOPModeGardop, "managed", "managed-gardop":
		return ARDOPModeGardop
	default:
		return strings.ToLower(strings.TrimSpace(mode))
	}
}

func normalizeGardopAudio(audio string) string {
	switch strings.ToLower(strings.TrimSpace(audio)) {
	case "", "auto":
		return DefaultGardopAudio
	case "malgo", "nosound", "wav":
		return strings.ToLower(strings.TrimSpace(audio))
	default:
		return strings.ToLower(strings.TrimSpace(audio))
	}
}

func normalizeGardopRig(rig string) string {
	switch strings.ToLower(strings.TrimSpace(rig)) {
	case "", "none", "off", "disabled":
		return DefaultGardopRig
	case "rigctld", "hamlib":
		return "rigctld"
	case "flrig":
		return "flrig"
	case "xmlrpc":
		return "xmlrpc"
	default:
		return strings.ToLower(strings.TrimSpace(rig))
	}
}

func normalizeIonLinkBandwidth(bw string) string {
	switch strings.TrimSpace(bw) {
	case "", "2300", "2300hz", "2300 Hz":
		return DefaultIonLinkBandwidth
	case "500", "500hz", "500 Hz":
		return "500"
	default:
		return strings.TrimSpace(bw)
	}
}

// IonLinkBandwidthHz returns 500 or 2300.
func (c Config) IonLinkBandwidthHz() int {
	if normalizeIonLinkBandwidth(c.IonLinkBandwidth) == "500" {
		return 500
	}
	return 2300
}

// ManagedGardop reports whether HamMail should auto-launch gardop.
func (c Config) ManagedGardop() bool {
	return c.Normalize().ARDOPMode == ARDOPModeGardop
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
