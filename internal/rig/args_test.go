package rig

import (
	"strings"
	"testing"
)

func TestRigctldArgsCAT(t *testing.T) {
	args := RigctldArgs(ManagedConfig{
		Model:     3073,
		Device:    "/dev/ttyUSB0",
		Baud:      "115200",
		PTTMethod: "CAT (Rig)",
		Port:      4532,
	})
	got := strings.Join(args, " ")
	want := "-m 3073 -t 4532 -T 127.0.0.1 -r /dev/ttyUSB0 -s 115200 -P RIG"
	if got != want {
		t.Fatalf("RigctldArgs =\n%s\nwant\n%s", got, want)
	}
}

func TestRigctldArgsPTTMethodsAndPort(t *testing.T) {
	cases := []struct {
		method string
		flag   string
	}{
		{"rts", "RTS"},
		{"DTR", "DTR"},
		{"none", "NONE"},
	}
	for _, tc := range cases {
		args := RigctldArgs(ManagedConfig{
			Model:     1042,
			Device:    "/dev/ttyACM0",
			PTTMethod: tc.method,
			PTTPort:   "/dev/ttyUSB1",
			Port:      4533,
			ExtraArgs: "-vvvv",
		})
		got := strings.Join(args, " ")
		if !strings.Contains(got, "-P "+tc.flag) {
			t.Errorf("%s: missing PTT type in %s", tc.method, got)
		}
		if !strings.Contains(got, "-p /dev/ttyUSB1") {
			t.Errorf("%s: missing separate PTT port in %s", tc.method, got)
		}
		if !strings.Contains(got, "-t 4533") || !strings.Contains(got, "-T 127.0.0.1") {
			t.Errorf("%s: listen args = %s", tc.method, got)
		}
		if !strings.HasSuffix(got, "-vvvv") {
			t.Errorf("%s: extra args = %s", tc.method, got)
		}
		if strings.Contains(got, "-s ") {
			t.Errorf("%s: default baud should omit -s: %s", tc.method, got)
		}
	}
}

func TestRigctldArgsOmitsMatchingPTTPortAndDefaultBaud(t *testing.T) {
	args := RigctldArgs(ManagedConfig{
		Model:     1,
		Device:    "/dev/ttyUSB0",
		Baud:      "Default",
		PTTMethod: "cat",
		PTTPort:   "/dev/ttyUSB0",
	})
	got := strings.Join(args, " ")
	if strings.Contains(got, " -p ") {
		t.Fatalf("same PTT port should be omitted: %s", got)
	}
	if strings.Contains(got, " -s ") {
		t.Fatalf("default baud should be omitted: %s", got)
	}
	if !strings.Contains(got, "-t 4532") {
		t.Fatalf("default port missing: %s", got)
	}
}
