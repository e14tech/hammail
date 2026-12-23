package licenses

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestEmbeddedFilesMatchRepoRoot(t *testing.T) {
	checkSame(t, "THIRD_PARTY_LICENSES", Text())
	checkSame(t, "LICENSE", LicenseText())
	checkSame(t, "go.mod", GoMod())
	checkSame(t, "LICENSE.gardop", GardopLicenseText())
	checkSame(t, "THIRD_PARTY_LICENSES.gardop", GardopThirdPartyText())
	checkSame(t, "LICENSE.ionlink", IonLinkLicenseText())
	checkSame(t, "THIRD_PARTY_LICENSES.ionlink", IonLinkThirdPartyText())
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

func TestCompiledModulesAreListed(t *testing.T) {
	root := filepath.Join("..", "..")
	cmd := exec.Command("go", "list", "-deps", "-f", "{{if and .Module (not .Module.Main)}}{{.Module.Path}}{{end}}", "./cmd/hammail")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list -deps ./cmd/hammail: %v", err)
	}
	listed := map[string]bool{}
	for _, c := range Components() {
		listed[c.Name] = true
	}
	seen := map[string]bool{}
	for _, line := range strings.Split(string(out), "\n") {
		mod := strings.TrimSpace(line)
		if mod == "" || seen[mod] {
			continue
		}
		seen[mod] = true
		if !listed[mod] {
			t.Errorf("module %s is compiled into ./cmd/hammail but missing from THIRD_PARTY_LICENSES", mod)
		}
	}
	if len(seen) == 0 {
		t.Fatal("go list reported no compiled modules")
	}
}

func TestAboutListIncludesLZHUFAndQt(t *testing.T) {
	comps := AboutComponents("0.6.0", "6.4.2")
	var sawHamMail, sawLZHUF, sawQt bool
	for _, c := range comps {
		switch c.Name {
		case "HamMail":
			sawHamMail = true
			if !strings.Contains(c.Body, "BSD 3-Clause License") {
				t.Fatal("HamMail row is missing the HamMail license text")
			}
		case "lzhuf":
			sawLZHUF = true
			if !strings.Contains(c.Body, "lzhuf compression code from JNOS 2") {
				t.Fatal("lzhuf row is missing the origin note")
			}
		case "Qt 6":
			sawQt = true
			if c.Version != "6.4.2" {
				t.Fatalf("Qt version = %q, want loaded version 6.4.2", c.Version)
			}
			if c.License != "LGPL-3.0" {
				t.Fatalf("Qt license = %q, want LGPL-3.0", c.License)
			}
		}
		if strings.TrimSpace(c.Body) == "" {
			t.Errorf("%s is missing license text", c.Name)
		}
	}
	if !sawHamMail || !sawLZHUF || !sawQt {
		t.Fatalf("About list missing HamMail=%v lzhuf=%v Qt=%v", sawHamMail, sawLZHUF, sawQt)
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
	}
}

func TestFormatVersionFirstLineAndShortTable(t *testing.T) {
	out := FormatVersion("0.6.0")
	lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
	if lines[0] != "hammail 0.6.0" {
		t.Fatalf("first line = %q, want %q", lines[0], "hammail 0.6.0")
	}
	if lines[len(lines)-1] != FullTextsHint {
		t.Fatalf("last line = %q, want %q", lines[len(lines)-1], FullTextsHint)
	}
	if !strings.Contains(out, runtime.Version()) {
		t.Fatalf("version output missing runtime Go version:\n%s", out)
	}
}

func TestCompanionAboutLists(t *testing.T) {
	gardop := GardopAboutComponents()
	if len(gardop) < 3 || gardop[0].Name != "gardop" {
		t.Fatalf("GardopAboutComponents = %v", names(gardop))
	}
	if !strings.Contains(gardop[0].Body, "BSD 3-Clause License") {
		t.Fatal("gardop row is missing gardop LICENSE text")
	}
	var sawARDOPCF bool
	for _, c := range gardop {
		if c.Name == "ardopcf" {
			sawARDOPCF = true
			if c.License != "MIT" || !strings.Contains(c.Body, "Copyright (c) 2014-2024 Rick Muething, John Wiseman, Peter LaRue") {
				t.Fatal("ardopcf row is missing its MIT license text")
			}
		}
	}
	if !sawARDOPCF {
		t.Fatal("gardop tab list is missing ardopcf")
	}
	ion := IonLinkAboutComponents()
	if len(ion) < 2 || ion[0].Name != "IonLink" {
		t.Fatalf("IonLinkAboutComponents = %v", names(ion))
	}
	if !strings.Contains(ion[0].Notes, "Installed separately") {
		t.Fatal("IonLink row does not say it is installed separately")
	}
	if !strings.Contains(IonLinkFullText(), IonLinkLicenseText()) || !strings.Contains(IonLinkFullText(), IonLinkThirdPartyText()) {
		t.Fatal("IonLink full text does not include both unchanged license files")
	}
	if !strings.Contains(GardopFullText(), GardopLicenseText()) || !strings.Contains(GardopFullText(), GardopThirdPartyText()) {
		t.Fatal("gardop full text does not include both unchanged license files")
	}
}

func TestParsedSectionsKeepEveryLine(t *testing.T) {
	checkFile(t, "HamMail", Text(), parseComponents(Text()))
	checkFile(t, "gardop", GardopThirdPartyText(), parseComponents(GardopThirdPartyText()))
	checkFile(t, "IonLink", IonLinkThirdPartyText(), parseComponents(IonLinkThirdPartyText()))

	for _, file := range []struct {
		name string
		text string
	}{
		{"HamMail", Text()},
		{"gardop", GardopThirdPartyText()},
		{"IonLink", IonLinkThirdPartyText()},
	} {
		var mini Component
		for _, c := range parseComponents(file.text) {
			if c.Name == "miniaudio" {
				mini = c
			}
		}
		if mini.Name == "" {
			t.Fatalf("%s is missing miniaudio", file.name)
		}
		shown := ComponentText(mini)
		for _, want := range []string{
			"ALTERNATIVE 1 - Public Domain (www.unlicense.org)",
			"This is free and unencumbered software released into the public domain.",
			"ALTERNATIVE 2 - MIT No Attribution",
			"Permission is hereby granted, free of charge, to any person obtaining a copy of",
		} {
			if !strings.Contains(shown, want) {
				t.Errorf("%s miniaudio text is missing %q", file.name, want)
			}
		}
		if !strings.Contains(shown, "David Reid") {
			t.Errorf("%s miniaudio text is missing the MIT No Attribution copyright", file.name)
		}
		if !strings.Contains(mini.Body, "ALTERNATIVE 1") || !strings.Contains(mini.Body, "ALTERNATIVE 2") {
			t.Errorf("%s miniaudio body is missing a license alternative", file.name)
		}
	}
}

func checkFile(t *testing.T, label, text string, comps []Component) {
	t.Helper()
	sections := splitComponentSections(text)
	if len(sections) != len(comps) {
		t.Fatalf("%s parsed %d components from %d sections", label, len(comps), len(sections))
	}
	for i, c := range comps {
		shown := ComponentText(c) + "\n" + c.Title + "\n" + c.Name + "\n" + c.Version + "\n" + c.License + "\n" + c.Notes + "\n" + c.URL + "\n" + c.Main + "\n" + c.Source + "\n" + c.Body
		for _, line := range strings.Split(sections[i], "\n") {
			trim := strings.TrimSpace(line)
			if trim == "" || isBar(line) {
				continue
			}
			if !strings.Contains(shown, trim) && !strings.Contains(shown, strings.TrimSpace(strings.TrimPrefix(trim, "Notes:"))) {
				// Header lines are stored without the field prefix.
				field := trim
				for _, prefix := range []string{"Name:", "Version:", "License:", "URL:", "Notes:", "Main:", "Source:"} {
					if strings.HasPrefix(trim, prefix) {
						field = strings.TrimSpace(strings.TrimPrefix(trim, prefix))
						break
					}
				}
				if field == "" || !strings.Contains(shown, field) {
					t.Errorf("%s component %s lost line %q", label, c.Name, trim)
				}
			}
		}
	}
}

func splitComponentSections(text string) []string {
	lines := strings.Split(text, "\n")
	var sections []string
	var cur []string
	in := false
	for i := 0; i < len(lines); i++ {
		if isSectionStart(lines, i) {
			if in {
				sections = append(sections, strings.Join(cur, "\n"))
			}
			cur = nil
			in = true
			continue
		}
		if in {
			cur = append(cur, lines[i])
		}
	}
	if in {
		sections = append(sections, strings.Join(cur, "\n"))
	}
	return sections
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
