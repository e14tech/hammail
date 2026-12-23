// Package licenses reports HamMail copyright, license, and third-party
// component data parsed from THIRD_PARTY_LICENSES.
package licenses

import (
	_ "embed"
	"fmt"
	"runtime"
	"strings"
	"text/tabwriter"
)

// License is the HamMail license identifier.
const License = "BSD-3-Clause"

// FullTextsHint is the last line of --version output.
const FullTextsHint = "Full list and license texts: hammail --licenses, Help > About HamMail, and THIRD_PARTY_LICENSES."

//go:embed THIRD_PARTY_LICENSES
var thirdPartyText string

//go:embed LICENSE
var licenseText string

//go:embed gomod.txt
var goModText string

// Component is one third-party entry from THIRD_PARTY_LICENSES.
type Component struct {
	Name    string
	Version string
	License string
	Notes   string
	URL     string
}

// Text returns the full THIRD_PARTY_LICENSES document.
func Text() string {
	return thirdPartyText
}

// LicenseText returns the HamMail LICENSE document.
func LicenseText() string {
	return licenseText
}

// GoMod returns the embedded go.mod used to pick short-list modules.
func GoMod() string {
	return goModText
}

// Copyright returns the copyright line from LICENSE.
func Copyright() string {
	for _, line := range strings.Split(licenseText, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "Copyright") {
			return line
		}
	}
	return "Copyright (c) 2026, Josh"
}

// Components returns every third-party component listed in THIRD_PARTY_LICENSES,
// with display versions filled in for the running binary.
func Components() []Component {
	return displayComponents(parseComponents(thirdPartyText))
}

// ShortComponents returns the short HamMail list: Go, every go.mod module,
// and Qt 6. Versions come from the running binary, go.mod, and the license file.
func ShortComponents() []Component {
	all := Components()
	byName := make(map[string]Component, len(all))
	for _, c := range all {
		byName[c.Name] = c
	}

	var out []Component
	if c, ok := byName["Go"]; ok {
		out = append(out, c)
	}
	for _, req := range goModRequires(goModText) {
		c, ok := byName[req.path]
		if !ok {
			c = Component{Name: req.path, Version: req.version}
		} else {
			c.Version = req.version
		}
		out = append(out, c)
	}
	if c, ok := byName["Qt 6"]; ok {
		out = append(out, c)
	}
	return out
}

// FormatVersion returns the hammail --version report. The first line is
// exactly "hammail " plus ver, matching the historical --version output.
func FormatVersion(ver string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "hammail %s\n", ver)
	fmt.Fprintf(&b, "%s\n", Copyright())
	fmt.Fprintf(&b, "License: %s\n", License)
	b.WriteByte('\n')
	b.WriteString(formatTable(ShortComponents()))
	b.WriteByte('\n')
	fmt.Fprintf(&b, "%s\n", FullTextsHint)
	return b.String()
}

// FormatLicenses returns the complete table and all HamMail license texts.
func FormatLicenses(ver string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "hammail %s, %s\n", ver, License)
	fmt.Fprintf(&b, "%s\n", Copyright())
	b.WriteByte('\n')
	b.WriteString(formatTable(Components()))
	b.WriteByte('\n')
	b.WriteString("--------\n\n")
	b.WriteString(licenseText)
	if !strings.HasSuffix(licenseText, "\n") {
		b.WriteByte('\n')
	}
	b.WriteByte('\n')
	b.WriteString(thirdPartyText)
	if !strings.HasSuffix(thirdPartyText, "\n") {
		b.WriteByte('\n')
	}
	return b.String()
}

// BuiltWithSummary returns the short aligned table used by --version.
func BuiltWithSummary() string {
	return formatTable(ShortComponents())
}

// FullSummary returns the complete aligned table used by --licenses.
func FullSummary() string {
	return formatTable(Components())
}

func formatTable(comps []Component) string {
	var b strings.Builder
	b.WriteString("Built with:\n")
	w := tabwriter.NewWriter(&b, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "component\tversion\tlicense")
	for _, c := range comps {
		fmt.Fprintf(w, "%s\t%s\t%s\n", c.Name, c.Version, c.License)
	}
	_ = w.Flush()
	return b.String()
}

func displayComponents(in []Component) []Component {
	out := make([]Component, len(in))
	copy(out, in)
	goVersion := runtime.Version()
	for i := range out {
		switch {
		case out[i].Name == "Go":
			out[i].Version = goVersion
		case out[i].Version == "" || out[i].Version == "with Go":
			out[i].Version = "with Go"
		}
	}
	return out
}

func parseComponents(text string) []Component {
	var out []Component
	var cur Component
	flush := func() {
		if cur.Name == "" {
			return
		}
		out = append(out, cur)
		cur = Component{}
	}
	for _, line := range strings.Split(text, "\n") {
		switch {
		case strings.HasPrefix(line, "Name:"):
			flush()
			cur.Name = strings.TrimSpace(strings.TrimPrefix(line, "Name:"))
		case strings.HasPrefix(line, "Version:"):
			cur.Version = strings.TrimSpace(strings.TrimPrefix(line, "Version:"))
		case strings.HasPrefix(line, "License:"):
			cur.License = strings.TrimSpace(strings.TrimPrefix(line, "License:"))
		case strings.HasPrefix(line, "Notes:"):
			cur.Notes = strings.TrimSpace(strings.TrimPrefix(line, "Notes:"))
			flush()
		case strings.HasPrefix(line, "URL:"):
			cur.URL = strings.TrimSpace(strings.TrimPrefix(line, "URL:"))
		}
	}
	flush()
	return out
}

type moduleReq struct {
	path, version string
}

func goModRequires(mod string) []moduleReq {
	var out []moduleReq
	inRequire := false
	for _, line := range strings.Split(mod, "\n") {
		trim := strings.TrimSpace(line)
		if trim == "require (" {
			inRequire = true
			continue
		}
		if inRequire && trim == ")" {
			inRequire = false
			continue
		}
		if trim == "" || strings.HasPrefix(trim, "//") {
			continue
		}
		fields := strings.Fields(trim)
		if strings.HasPrefix(trim, "require ") {
			fields = strings.Fields(strings.TrimPrefix(trim, "require "))
		} else if !inRequire {
			continue
		}
		if len(fields) >= 2 && strings.Contains(fields[0], ".") {
			out = append(out, moduleReq{path: fields[0], version: fields[1]})
		}
	}
	return out
}
