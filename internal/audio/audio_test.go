package audio

import (
	"testing"
)

const gardopList = `capture:
  [0] Built-in Microphone
  [1] USB Audio Codec
playback:
  [2] Built-in Speakers
  [3] USB Audio Codec
`

const ionlinkList = `capture	id-mic	Built-in Microphone default
capture	id-usb	USB Audio Codec
playback	id-spk	Built-in Speakers default
playback	id-usb-out	USB Audio Codec
`

func TestParseGardopList(t *testing.T) {
	cat := ParseGardopList(gardopList)
	if cat.Source != "gardop" {
		t.Fatalf("source = %q", cat.Source)
	}
	if len(cat.Capture) != 2 || len(cat.Playback) != 2 {
		t.Fatalf("devices capture=%d playback=%d", len(cat.Capture), len(cat.Playback))
	}
	if cat.Capture[1].Name != "USB Audio Codec" || cat.Capture[1].Index != 1 {
		t.Fatalf("capture = %+v", cat.Capture[1])
	}
	if cat.Playback[1].Name != "USB Audio Codec" || cat.Playback[1].Index != 1 || cat.Playback[1].ListIndex != 3 {
		t.Fatalf("playback = %+v", cat.Playback[1])
	}
	idx, dev, err := ResolveLiveIndex("3", cat.Playback)
	if err != nil || idx != 1 || dev.Name != "USB Audio Codec" {
		t.Fatalf("gardop list-audio playback index = %d %+v %v", idx, dev, err)
	}
}

func TestParseIonLinkList(t *testing.T) {
	cat := ParseIonLinkList(ionlinkList)
	if len(cat.Capture) != 2 || cat.Capture[0].Name != "Built-in Microphone" || !cat.Capture[0].IsDefault {
		t.Fatalf("capture = %+v", cat.Capture)
	}
	if cat.Playback[1].ID != "id-usb-out" || cat.Playback[1].Name != "USB Audio Codec" {
		t.Fatalf("playback = %+v", cat.Playback[1])
	}
}

func TestParseOSFallbacks(t *testing.T) {
	pulse := ParsePactlShort("0\talsa_input.usb-0d8c.analog-stereo\tmodule-alsa-card.c\ts16le 2ch 44100Hz\tSUSPENDED\n1\talsa_output.pci.monitor\tmodule\n", true)
	if len(pulse) != 1 || pulse[0].Name != "alsa_input.usb-0d8c.analog-stereo" {
		t.Fatalf("pulse capture = %+v", pulse)
	}
	alsa := ParseALSAHardware("**** List of CAPTURE Hardware Devices ****\ncard 1: Device [USB Audio CODEC], device 0: USB Audio [USB Audio]\n", true)
	if len(alsa) != 1 || alsa[0].Name != "USB Audio CODEC" {
		t.Fatalf("alsa = %+v", alsa)
	}
}

func TestChoicesDefaultPreservesMissingAndStoresNames(t *testing.T) {
	devices := ParseGardopList(gardopList).Capture
	got := Choices(devices, "")
	if len(got) < 3 || got[0].Label != DefaultLabel || got[0].Value != "" {
		t.Fatalf("default choices = %+v", got)
	}
	if ConfigValue("Default", devices) != "" {
		t.Fatal("Default should store empty")
	}
	if ConfigValue("USB Audio Codec", devices) != "USB Audio Codec" {
		t.Fatal("named selection should store the stable name")
	}
	if ConfigValue("1", devices) != "USB Audio Codec" {
		t.Fatalf("legacy integer should migrate to the named device, got %q", ConfigValue("1", devices))
	}

	missing := Choices(devices, "SignaLink USB")
	last := missing[len(missing)-1]
	if last.Value != "SignaLink USB" {
		t.Fatalf("missing saved device was dropped: %+v", missing)
	}
	if SelectedChoice(devices, "SignaLink USB") != "SignaLink USB" {
		t.Fatal("unplugged saved device should stay selected")
	}
}

func TestResolveLiveIndexAfterReorder(t *testing.T) {
	before := []Device{
		{Index: 0, Name: "USB Audio Codec", Capture: true},
		{Index: 1, Name: "Built-in Microphone", Capture: true},
	}
	idx, dev, err := ResolveLiveIndex("USB Audio Codec", before)
	if err != nil || idx != 0 || dev.Name != "USB Audio Codec" {
		t.Fatalf("before = %d %+v %v", idx, dev, err)
	}

	after := []Device{
		{Index: 0, Name: "Headset Microphone", Capture: true},
		{Index: 1, Name: "USB Audio Codec", Capture: true},
		{Index: 2, Name: "Built-in Microphone", Capture: true},
	}
	idx, dev, err = ResolveLiveIndex("USB Audio Codec", after)
	if err != nil || idx != 1 || dev.Name != "USB Audio Codec" {
		t.Fatalf("reordered name = %d %+v %v", idx, dev, err)
	}

	idx, _, err = ResolveLiveIndex("0", after)
	if err != nil || idx != 0 {
		t.Fatalf("legacy integer 0 after reorder = %d %v", idx, err)
	}
}

func TestResolveLiveIndexMissingDevice(t *testing.T) {
	live := []Device{
		{Index: 0, Name: "Built-in Microphone", Capture: true},
	}
	if _, _, err := ResolveLiveIndex("USB Audio Codec", live); err == nil {
		t.Fatal("expected missing named device error")
	}
	if _, _, err := ResolveLiveIndex("4", live); err == nil {
		t.Fatal("expected missing integer index error")
	}
}

func TestLaunchArgNameAndIndexOnly(t *testing.T) {
	live := []Device{
		{Index: 0, Name: "Headset Microphone", Capture: true},
		{Index: 1, Name: "USB Audio Codec", Capture: true},
	}

	got, err := LaunchArg("USB Audio Codec", live, ModemGardop)
	if err != nil || got != "USB Audio Codec" {
		t.Fatalf("gardop name launch = %q %v", got, err)
	}
	got, err = LaunchArg("1", live, ModemGardop)
	if err != nil || got != "USB Audio Codec" {
		t.Fatalf("gardop legacy integer should launch by name, got %q %v", got, err)
	}
	got, err = LaunchArg("USB Audio Codec", live, ModemIonLink)
	if err != nil || got != "USB Audio Codec" {
		t.Fatalf("ionlink name launch = %q %v", got, err)
	}

	got, err = LaunchArg("USB Audio Codec", live, ModemIndexOnly)
	if err != nil || got != "1" {
		t.Fatalf("index-only launch = %q %v", got, err)
	}

	reordered := []Device{
		{Index: 0, Name: "USB Audio Codec", Capture: true},
		{Index: 1, Name: "Headset Microphone", Capture: true},
	}
	got, err = LaunchArg("USB Audio Codec", reordered, ModemIndexOnly)
	if err != nil || got != "0" {
		t.Fatalf("index-only after reorder = %q %v", got, err)
	}

	if _, err := LaunchArg("USB Audio Codec", []Device{{Index: 0, Name: "Built-in Microphone"}}, ModemIndexOnly); err == nil {
		t.Fatal("index-only launch must fail when the named device is unplugged")
	}
	got, err = LaunchArg("USB Audio Codec", []Device{{Index: 0, Name: "Built-in Microphone"}}, ModemGardop)
	if err != nil || got != "USB Audio Codec" {
		t.Fatalf("missing named gardop device should be passed through, got %q %v", got, err)
	}
	got, err = LaunchArg("Default", live, ModemGardop)
	if err != nil || got != "" {
		t.Fatalf("default launch = %q %v", got, err)
	}
}

func TestIonLinkIDMatch(t *testing.T) {
	devices := ParseIonLinkList(ionlinkList).Capture
	idx, dev, err := ResolveLiveIndex("id-usb", devices)
	if err != nil || idx != 1 || dev.Name != "USB Audio Codec" {
		t.Fatalf("id match = %d %+v %v", idx, dev, err)
	}
}
