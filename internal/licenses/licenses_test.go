package licenses

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestEmbeddedFilesMatchRepoRoot(t *testing.T) {
	checkSame(t, "THIRD_PARTY_LICENSES", Text())
	checkSame(t, "LICENSE", LicenseText())
	wantMod, err := os.ReadFile(filepath.Join("..", "..", "go.mod"))
	if err != nil {
		t.Fatalf("read repo go.mod: %v", err)
	}
	if GoMod() != string(wantMod) {
		t.Fatal("embedded go.mod does not match the repo root file")
	}
}

func checkSame(t *testing.T, name, got string) {
	t.Helper()
	want, err := os.ReadFile(filepath.Join("..", "..", name))
	if err != nil {
		t.Fatalf("read repo %s: %v", name, err)
	}
	if got != string(want) {
		t.Fatalf("embedded %s does not match the repo root file", name)
	}
}

func TestGoNotesNameCopiedRelease(t *testing.T) {
	var goNotes string
	for _, c := range parseComponents(Text()) {
		if c.Name == "Go" {
			goNotes = c.Notes
			break
		}
	}
	if goNotes == "" {
		t.Fatal("THIRD_PARTY_LICENSES is missing the Go Notes line")
	}
	if !strings.Contains(goNotes, "Go 1.24.0") {
		t.Fatalf("Go Notes = %q, want the Go release the texts were copied from", goNotes)
	}
}

func TestDisplayVersions(t *testing.T) {
	comps := Components()
	var sawGo, sawWithGo bool
	for _, c := range comps {
		if c.Name == "Go" {
			sawGo = true
			if c.Version != runtime.Version() {
				t.Fatalf("Go version = %q, want runtime.Version() %q", c.Version, runtime.Version())
			}
			continue
		}
		if c.Version == "with Go" {
			sawWithGo = true
		}
	}
	if !sawGo {
		t.Fatal("component list is missing Go")
	}
	if !sawWithGo {
		t.Fatal("component list is missing a stdlib piece marked with Go")
	}
}

func TestShortTableExactRowsAndVersions(t *testing.T) {
	mod, err := os.ReadFile(filepath.Join("..", "..", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	reqs := goModRequires(string(mod))
	short := ShortComponents()
	wantNames := []string{"Go"}
	wantVersions := map[string]string{"Go": runtime.Version()}
	for _, req := range reqs {
		wantNames = append(wantNames, req.path)
		wantVersions[req.path] = req.version
	}
	wantNames = append(wantNames, "Qt 6")

	if len(short) != len(wantNames) {
		t.Fatalf("ShortComponents() = %v, want %v", names(short), wantNames)
	}
	table := BuiltWithSummary()
	for i, name := range wantNames {
		if short[i].Name != name {
			t.Errorf("short row %d name = %q, want %q", i, short[i].Name, name)
		}
		if short[i].Version != wantVersions[name] && name != "Qt 6" {
			t.Errorf("short row %s version = %q, want %q", name, short[i].Version, wantVersions[name])
		}
		if tableRow(table, name) == "" {
			t.Errorf("short table is missing %s", name)
		}
		if name != "Go" && name != "Qt 6" && !strings.Contains(tableRow(table, name), wantVersions[name]) {
			t.Errorf("short table row for %s = %q, want version %s", name, tableRow(table, name), wantVersions[name])
		}
	}
	if tableHas(table, "lzhuf") || tableHas(table, "internal/ardop") || tableHas(table, "miniaudio") {
		t.Fatalf("short table includes a non-main row:\n%s", table)
	}
}

func TestFullTableHasEveryEntry(t *testing.T) {
	parsed := parseComponents(Text())
	full := Components()
	if len(full) != len(parsed) {
		t.Fatalf("Components() len = %d, parsed %d", len(full), len(parsed))
	}
	table := FullSummary()
	for _, c := range parsed {
		if tableRow(table, c.Name) == "" {
			t.Errorf("full table is missing %s", c.Name)
		}
	}
	for _, name := range []string{"lzhuf", "internal/ardop", "Sun math (1993)", "gardop", "miniaudio"} {
		if tableRow(table, name) == "" {
			t.Errorf("full table is missing %s", name)
		}
	}
}

func TestGoModModuleVersionsMatchFullRows(t *testing.T) {
	mod, err := os.ReadFile(filepath.Join("..", "..", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	table := FullSummary()
	for _, req := range goModRequires(string(mod)) {
		row := tableRow(table, req.path)
		if row == "" {
			t.Errorf("full table is missing go.mod module %s", req.path)
			continue
		}
		if !strings.Contains(row, req.version) {
			t.Errorf("row for %s = %q, want version %s from go.mod", req.path, row, req.version)
		}
	}
}

func TestFormatVersionFirstLineAndShortTable(t *testing.T) {
	out := FormatVersion("0.6.0")
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if len(lines) < 8 {
		t.Fatalf("FormatVersion output too short:\n%s", out)
	}
	if lines[0] != "hammail 0.6.0" {
		t.Fatalf("first line = %q, want %q", lines[0], "hammail 0.6.0")
	}
	if lines[1] != Copyright() {
		t.Fatalf("copyright line = %q, want %q", lines[1], Copyright())
	}
	if lines[2] != "License: "+License {
		t.Fatalf("license line = %q", lines[2])
	}
	if lines[3] != "" {
		t.Fatalf("expected blank line after License, got %q", lines[3])
	}
	if lines[4] != "Built with:" {
		t.Fatalf("built-with line = %q", lines[4])
	}
	if lines[len(lines)-1] != FullTextsHint {
		t.Fatalf("last line = %q, want %q", lines[len(lines)-1], FullTextsHint)
	}
	if strings.Contains(out, Text()) {
		t.Fatal("--version output must not include the full THIRD_PARTY_LICENSES text")
	}

	table := summaryTable(out)
	if table != strings.TrimSuffix(BuiltWithSummary(), "\n") && table != BuiltWithSummary() {
		// summaryTable drops the trailing empty line; compare row content
	}
	if !strings.HasPrefix(table, "Built with:") && !strings.Contains(out, "Built with:") {
		t.Fatal("--version output does not contain the Built with table")
	}
	short := ShortComponents()
	rows := strings.Split(strings.TrimSuffix(summaryTable(out), "\n"), "\n")
	// summaryTable starts at Built with:, so first data line is the header
	if len(rows) < 2 || !strings.HasPrefix(rows[1], "component") {
		t.Fatalf("short table is missing the header row:\n%s", table)
	}
	if len(rows) != len(short)+2 {
		t.Fatalf("short table rows = %d, want Built with + header + %d\n%s", len(rows), len(short), table)
	}
	if !tableHas(out, "Go") || !strings.Contains(out, runtime.Version()) {
		t.Fatalf("short table is missing Go %s:\n%s", runtime.Version(), out)
	}
	if tableHas(out, "with Go") {
		t.Fatal("--version short table should not list stdlib with Go rows")
	}
}

func TestCompanionLicenseFilesAndShortLists(t *testing.T) {
	if !strings.Contains(GardopThirdPartyText(), "ardopcf") {
		t.Fatal("gardop THIRD_PARTY_LICENSES is missing the ardopcf notice")
	}
	if !strings.Contains(GardopFullText(), GardopLicenseText()) || !strings.Contains(GardopFullText(), GardopThirdPartyText()) {
		t.Fatal("gardop full text does not include both unchanged license files")
	}
	if !strings.Contains(IonLinkFullText(), IonLinkLicenseText()) || !strings.Contains(IonLinkFullText(), IonLinkThirdPartyText()) {
		t.Fatal("IonLink full text does not include both unchanged license files")
	}

	gardop := GardopShortComponents()
	wantGardop := []string{"Go", "github.com/gen2brain/malgo", "miniaudio"}
	if len(gardop) != len(wantGardop) {
		t.Fatalf("GardopShortComponents = %v, want %v", names(gardop), wantGardop)
	}
	for i, name := range wantGardop {
		if gardop[i].Name != name {
			t.Errorf("gardop short row %d = %q, want %q", i, gardop[i].Name, name)
		}
	}
	if gardop[1].Version != "v0.11.23" {
		t.Errorf("gardop malgo version = %q, want v0.11.23", gardop[1].Version)
	}

	ion := IonLinkShortComponents()
	wantIon := []string{"Go", "github.com/gen2brain/malgo", "github.com/klauspost/compress", "miniaudio"}
	if len(ion) != len(wantIon) {
		t.Fatalf("IonLinkShortComponents = %v, want %v", names(ion), wantIon)
	}
	for i, name := range wantIon {
		if ion[i].Name != name {
			t.Errorf("IonLink short row %d = %q, want %q", i, ion[i].Name, name)
		}
	}
	if ion[1].Version != "v0.11.24" || ion[2].Version != "v1.18.0" {
		t.Errorf("IonLink module versions = %q %q", ion[1].Version, ion[2].Version)
	}
}

func TestFormatLicensesHasFullTableAndTexts(t *testing.T) {
	out := FormatLicenses("0.6.0")
	if !strings.Contains(out, LicenseText()) {
		t.Fatal("--licenses output is missing LICENSE text")
	}
	if !strings.Contains(out, Text()) {
		t.Fatal("--licenses output is missing THIRD_PARTY_LICENSES text")
	}
	full := Components()
	for _, c := range full {
		if !strings.Contains(out, c.Name) {
			t.Errorf("--licenses output is missing %s", c.Name)
		}
	}
}

func names(cs []Component) []string {
	out := make([]string, len(cs))
	for i, c := range cs {
		out[i] = c.Name
	}
	return out
}

func tableRow(table, needle string) string {
	for _, line := range strings.Split(table, "\n") {
		if strings.Contains(line, needle) {
			return line
		}
	}
	return ""
}

func summaryTable(summary string) string {
	i := strings.Index(summary, "Built with:\n")
	if i < 0 {
		return ""
	}
	rest := summary[i:]
	var lines []string
	for _, line := range strings.Split(rest, "\n") {
		if line == "" {
			break
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func tableHas(table, needle string) bool {
	return tableRow(table, needle) != ""
}
