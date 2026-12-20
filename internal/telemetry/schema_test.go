package telemetry

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"
)

func TestParseStatusFrameAndFFT(t *testing.T) {
	statusLine := `{"type":"status","state":"ISS","ptt":true,"busy":false,"mycall":"n0call","remote":"k4hvf","mode":"4PSK.500.100","snr_db":12.5,"quality":87,"rx_level":0.42,"tx_bps":1200,"rx_bps":800,"ts":1710000000000}`
	ev, err := ParseLine(statusLine)
	if err != nil {
		t.Fatalf("status: %v", err)
	}
	if ev == nil || ev.Status == nil {
		t.Fatal("expected status event")
	}
	if ev.Status.State != StateISS || !ev.Status.PTT || ev.Status.MyCall != "N0CALL" || ev.Status.Remote != "K4HVF" {
		t.Fatalf("status = %+v", ev.Status)
	}
	if ev.Status.SNRdB != 12.5 || ev.Status.Quality != 87 || ev.Status.TXBps != 1200 {
		t.Fatalf("status metrics = %+v", ev.Status)
	}

	frameLine := `{"type":"frame","dir":"tx","frame":"DataACK","detail":"even","ts":1710000000100}`
	ev, err = ParseLine(frameLine)
	if err != nil {
		t.Fatalf("frame: %v", err)
	}
	if ev == nil || ev.Frame == nil || ev.Frame.Dir != DirTX || ev.Frame.Frame != "DataACK" {
		t.Fatalf("frame = %+v", ev)
	}
	if got := FormatFrame(*ev.Frame); got != "TX  DataACK  even" {
		t.Fatalf("FormatFrame = %q", got)
	}

	fftLine := `{"type":"fft","min_hz":300,"max_hz":2800,"bins":[0.1,0.5,0.9],"ts":1710000000200}`
	ev, err = ParseLine(fftLine)
	if err != nil {
		t.Fatalf("fft: %v", err)
	}
	if ev == nil || ev.FFT == nil || ev.FFT.MinHz != 300 || len(ev.FFT.Bins) != 3 {
		t.Fatalf("fft = %+v", ev)
	}
}

func TestParseLineIgnoresLogsAndUnknownTypes(t *testing.T) {
	for _, line := range []string{
		"",
		"gardop 0.3.0 listening command 127.0.0.1:8515 data 127.0.0.1:8516",
		`{"type":"debug","msg":"noop"}`,
	} {
		ev, err := ParseLine(line)
		if err != nil {
			t.Fatalf("ParseLine(%q): %v", line, err)
		}
		if ev != nil {
			t.Fatalf("ParseLine(%q) = %+v, want nil", line, ev)
		}
	}
}

func TestParseLineRejectsMalformedJSON(t *testing.T) {
	if _, err := ParseLine(`{"type":"status"`); err == nil {
		t.Fatal("expected malformed JSON error")
	}
}

func TestReadNDJSONAndTCP(t *testing.T) {
	src := strings.NewReader(strings.Join([]string{
		"not json",
		`{"type":"status","state":"DISC","ptt":false,"busy":true,"mycall":"W1AW","remote":"","mode":"","snr_db":0,"quality":0,"rx_level":0.1,"tx_bps":0,"rx_bps":0,"ts":1}`,
		`{"type":"frame","dir":"rx","frame":"ConReq500M","detail":"W1AW>K4HVF","ts":2}`,
		`{"type":"fft","bins":[0,1],"ts":3}`,
	}, "\n") + "\n")

	var got []string
	if err := ReadNDJSON(context.Background(), src, func(ev Event) {
		got = append(got, ev.Type)
	}); err != nil {
		t.Fatalf("ReadNDJSON: %v", err)
	}
	if strings.Join(got, ",") != "status,frame,fft" {
		t.Fatalf("events = %v", got)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		_, _ = conn.Write([]byte(`{"type":"status","state":"IRS","ptt":false,"busy":false,"mycall":"N0CALL","remote":"W1AW","mode":"4FSK.500.100","snr_db":8,"quality":70,"rx_level":0.3,"tx_bps":0,"rx_bps":400,"ts":9}` + "\n"))
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var remote string
	if err := DialTCP(ctx, ln.Addr().String(), func(ev Event) {
		if ev.Status != nil {
			remote = ev.Status.Remote
			cancel()
		}
	}); err != nil && ctx.Err() == nil {
		t.Fatalf("DialTCP: %v", err)
	}
	if remote != "W1AW" {
		t.Fatalf("remote = %q, want W1AW", remote)
	}
}

func TestHubSnapshot(t *testing.T) {
	h := &Hub{}
	h.Handle(Event{Type: TypeStatus, Status: &Status{State: StateISS, Remote: "K4HVF"}})
	h.Handle(Event{Type: TypeFrame, Frame: &Frame{Dir: DirTX, Frame: "IDLE"}})
	snap := h.Snapshot()
	if !snap.HasStatus || snap.Status.Remote != "K4HVF" {
		t.Fatalf("snapshot status = %+v", snap)
	}
	if len(snap.Frames) != 1 || snap.Frames[0].Frame != "IDLE" {
		t.Fatalf("snapshot frames = %+v", snap.Frames)
	}
}
