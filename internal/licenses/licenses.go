// Package licenses reports HamMail copyright, license, and third-party
// component data parsed from the embedded notice files.
package licenses

import (
	"fmt"
	"runtime"
	"strings"
	"text/tabwriter"

	"github.com/e14tech/hammail"
)

// License is the HamMail license identifier.
const License = "BSD-3-Clause"

// Credit is the project credit shown in the About window.
const Credit = "Josh Ernzen (KE0CPH) / e14tech"

// Description is the one-line About window summary.
const Description = "Native Winlink mailbox for Telnet CMS, ARDOP/gardop, and IonLink."

// FullTextsHint is the last line of --version output.
const FullTextsHint = "Full list and license texts: hammail --licenses, Help > About HamMail, and THIRD_PARTY_LICENSES."

// Component is one license entry shown in About and --licenses.
type Component struct {
	Title   string
	Name    string
	Version string
	License string
	Notes   string
	URL     string
	Main    string
	Source  string
	Body    string
}

// Text returns the full THIRD_PARTY_LICENSES document.
func Text() string {
	return hammail.ThirdPartyLicenses
}

// LicenseText returns the HamMail LICENSE document.
func LicenseText() string {
	return hammail.License
}

// GoMod returns the embedded go.mod used to check compiled modules.
func GoMod() string {
	return hammail.GoMod
}

// Copyright returns the copyright line from LICENSE.
func Copyright() string {
	for _, line := range strings.Split(hammail.License, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "Copyright") {
			return line
		}
	}
	return "Copyright (c) 2026, Josh"
}

// HamMailComponent is HamMail's own license row for the About window.
func HamMailComponent(ver string) Component {
	return Component{
		Name:    "HamMail",
		Version: ver,
		License: License,
		Body:    hammail.License,
	}
}

// Components returns every third-party component listed in THIRD_PARTY_LICENSES,
// with display versions filled in for the running binary.
func Components() []Component {
	return displayComponents(parseComponents(hammail.ThirdPartyLicenses))
}

// AboutComponents returns HamMail plus every THIRD_PARTY_LICENSES component.
func AboutComponents(ver, qtVersion string) []Component {
	out := []Component{HamMailComponent(ver)}
	for _, c := range Components() {
		if c.Name == "Qt 6" {
			if qtVersion != "" {
				c.Version = qtVersion
			}
			c.License = "LGPL-3.0"
			if c.Notes == "" {
				c.Notes = "Dynamically linked."
			} else if !strings.Contains(strings.ToLower(c.Notes), "dynamically linked") {
				c.Notes = "Dynamically linked. " + c.Notes
			}
		}
		out = append(out, c)
	}
	return out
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
	for _, req := range goModRequires(hammail.GoMod) {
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
	b.WriteString(hammail.License)
	if !strings.HasSuffix(hammail.License, "\n") {
		b.WriteByte('\n')
	}
	b.WriteByte('\n')
	b.WriteString(hammail.ThirdPartyLicenses)
	if !strings.HasSuffix(hammail.ThirdPartyLicenses, "\n") {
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

// ComponentText returns the selectable license text for one component.
func ComponentText(c Component) string {
	var b strings.Builder
	if c.Title != "" {
		fmt.Fprintf(&b, "%s\n", c.Title)
	}
	fmt.Fprintf(&b, "%s\n", c.Name)
	if c.Version != "" {
		fmt.Fprintf(&b, "Version: %s\n", c.Version)
	}
	if c.License != "" {
		fmt.Fprintf(&b, "License: %s\n", c.License)
	}
	if c.Notes != "" {
		fmt.Fprintf(&b, "\n%s\n", c.Notes)
	}
	if c.Source != "" {
		fmt.Fprintf(&b, "\n%s\n", c.Source)
	}
	if c.Body != "" {
		b.WriteByte('\n')
		b.WriteString(c.Body)
		if !strings.HasSuffix(c.Body, "\n") {
			b.WriteByte('\n')
		}
	}
	return b.String()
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
		case out[i].Name == "Go" || strings.HasPrefix(out[i].Name, "Go runtime"):
			if out[i].Name != "Go" {
				out[i].Name = "Go"
			}
			out[i].Version = goVersion
		case out[i].Version == "" || out[i].Version == "with Go" || out[i].Version == "runtime":
			out[i].Version = "with Go"
		}
	}
	return out
}

func parseComponents(text string) []Component {
	lines := strings.Split(text, "\n")
	var out []Component
	var cur Component
	var body []string
	inBody := false
	lastHeader := ""
	flush := func() {
		if cur.Name == "" {
			return
		}
		cur.Body = strings.TrimSpace(strings.Join(body, "\n"))
		out = append(out, cur)
		cur = Component{}
		body = nil
		inBody = false
		lastHeader = ""
	}
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		if isSectionStart(lines, i) {
			flush()
			cur.Title = strings.TrimSpace(lines[i+1])
			i += 2
			continue
		}
		trimmed := strings.TrimSpace(line)
		if !inBody {
			switch {
			case strings.HasPrefix(trimmed, "Name:"):
				cur.Name = strings.TrimSpace(strings.TrimPrefix(trimmed, "Name:"))
				lastHeader = "Name"
				continue
			case strings.HasPrefix(trimmed, "Version:"):
				cur.Version = strings.TrimSpace(strings.TrimPrefix(trimmed, "Version:"))
				lastHeader = "Version"
				continue
			case strings.HasPrefix(trimmed, "License:"):
				cur.License = strings.TrimSpace(strings.TrimPrefix(trimmed, "License:"))
				lastHeader = "License"
				continue
			case strings.HasPrefix(trimmed, "URL:"):
				cur.URL = strings.TrimSpace(strings.TrimPrefix(trimmed, "URL:"))
				lastHeader = "URL"
				continue
			case strings.HasPrefix(trimmed, "Main:"):
				cur.Main = strings.TrimSpace(strings.TrimPrefix(trimmed, "Main:"))
				lastHeader = "Main"
				continue
			case strings.HasPrefix(trimmed, "Notes:"):
				cur.Notes = strings.TrimSpace(strings.TrimPrefix(trimmed, "Notes:"))
				lastHeader = "Notes"
				continue
			case strings.HasPrefix(trimmed, "Source:"):
				cur.Source = strings.TrimSpace(strings.TrimPrefix(trimmed, "Source:"))
				lastHeader = "Source"
				continue
			case trimmed == "":
				if cur.Name != "" && (cur.Notes != "" || cur.Source != "" || cur.License != "") {
					inBody = true
				}
				continue
			case strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t"):
				switch lastHeader {
				case "Notes":
					cur.Notes += " " + trimmed
				case "Source":
					cur.Source += " " + trimmed
				case "License":
					cur.License += " " + trimmed
				}
				continue
			default:
				if cur.Name != "" {
					inBody = true
				}
			}
		}
		if inBody {
			body = append(body, line)
		}
	}
	flush()
	return out
}

func isSectionStart(lines []string, i int) bool {
	if i+2 >= len(lines) || !isBar(lines[i]) || !isBar(lines[i+2]) {
		return false
	}
	for j := i + 3; j < len(lines); j++ {
		if j+2 < len(lines) && isBar(lines[j]) && isBar(lines[j+2]) && looksLikeSectionTitle(lines, j) {
			return false
		}
		if strings.HasPrefix(strings.TrimSpace(lines[j]), "Name:") {
			return true
		}
	}
	return false
}

func looksLikeSectionTitle(lines []string, i int) bool {
	if i+2 >= len(lines) || !isBar(lines[i]) || !isBar(lines[i+2]) {
		return false
	}
	for j := i + 3; j < len(lines) && j < i+12; j++ {
		if strings.HasPrefix(strings.TrimSpace(lines[j]), "Name:") {
			return true
		}
	}
	return false
}

func isBar(line string) bool {
	if len(line) < 8 {
		return false
	}
	for _, r := range line {
		if r != '-' && r != '=' {
			return false
		}
	}
	return true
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
