package rig

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestDiscoverSerialPortsLinux(t *testing.T) {
	files := map[string][]string{
		"/dev/serial/by-id/*": {"/dev/serial/by-id/usb-FTDI_A", "/dev/serial/by-id/usb-Icom_B"},
		"/dev/ttyUSB*":        {"/dev/ttyUSB0", "/dev/ttyUSB1"},
		"/dev/ttyACM*":        {"/dev/ttyACM0"},
	}
	glob := func(pattern string) ([]string, error) {
		return files[pattern], nil
	}
	stat := func(path string) (os.FileInfo, error) {
		return fakeInfo{name: filepath.Base(path)}, nil
	}
	got := discoverSerialPorts("linux", glob, stat)
	want := []string{
		"/dev/serial/by-id/usb-FTDI_A",
		"/dev/serial/by-id/usb-Icom_B",
		"/dev/ttyUSB0",
		"/dev/ttyUSB1",
		"/dev/ttyACM0",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ports = %v, want %v", got, want)
	}
}

func TestDiscoverSerialPortsDarwinSkipsBluetooth(t *testing.T) {
	glob := func(pattern string) ([]string, error) {
		if pattern != "/dev/cu.*" {
			t.Fatalf("pattern = %q", pattern)
		}
		return []string{
			"/dev/cu.Bluetooth-Incoming-Port",
			"/dev/cu.usbserial-1410",
			"/dev/cu.debug-console",
			"/dev/cu.SLAB_USBtoUART",
		}, nil
	}
	stat := func(path string) (os.FileInfo, error) {
		return fakeInfo{name: filepath.Base(path)}, nil
	}
	got := discoverSerialPorts("darwin", glob, stat)
	want := []string{"/dev/cu.SLAB_USBtoUART", "/dev/cu.usbserial-1410"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ports = %v, want %v", got, want)
	}
}

func TestDiscoverSerialPortsSkipsMissing(t *testing.T) {
	glob := func(pattern string) ([]string, error) {
		return []string{"/dev/ttyUSB0", "/dev/ttyUSB1"}, nil
	}
	stat := func(path string) (os.FileInfo, error) {
		if path == "/dev/ttyUSB1" {
			return nil, os.ErrNotExist
		}
		return fakeInfo{name: filepath.Base(path)}, nil
	}
	got := discoverSerialPorts("linux", glob, stat)
	if len(got) != 1 || got[0] != "/dev/ttyUSB0" {
		t.Fatalf("ports = %v", got)
	}
}

type fakeInfo struct {
	name string
}

func (f fakeInfo) Name() string       { return f.name }
func (f fakeInfo) Size() int64        { return 0 }
func (f fakeInfo) Mode() os.FileMode  { return 0 }
func (f fakeInfo) ModTime() time.Time { return time.Time{} }
func (f fakeInfo) IsDir() bool        { return false }
func (f fakeInfo) Sys() any           { return nil }
