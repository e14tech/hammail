package licenses

import (
	"strings"

	"github.com/e14tech/hammail"
)

// GardopLicenseText returns gardop's LICENSE, copied unchanged.
func GardopLicenseText() string { return hammail.GardopLicense }

// IonLinkLicenseText returns IonLink's LICENSE from ionlink main.
func IonLinkLicenseText() string { return hammail.IonLinkLicense }

// IonLinkThirdPartyText returns IonLink's THIRD_PARTY_LICENSES from ionlink main.
func IonLinkThirdPartyText() string { return hammail.IonLinkThirdPartyLicenses }

// GardopAboutComponents returns gardop's own license plus the gardop parts of
// HamMail's THIRD_PARTY_LICENSES.
func GardopAboutComponents() []Component {
	out := []Component{{
		Name:    "gardop",
		Version: "v0.4.0",
		License: "BSD-3-Clause",
		Notes:   "Companion TNC shipped next to hammail.",
		Body:    hammail.GardopLicense,
	}}
	for _, c := range Components() {
		switch c.Name {
		case "gardop", "github.com/gen2brain/malgo", "miniaudio":
			if c.Name == "gardop" {
				continue
			}
			out = append(out, c)
		}
	}
	return out
}

// IonLinkAboutComponents returns IonLink's own license plus every component
// in IonLink's THIRD_PARTY_LICENSES from ionlink main.
func IonLinkAboutComponents() []Component {
	out := []Component{{
		Name:    "IonLink",
		Version: "main",
		License: "BSD-3-Clause",
		Notes:   "Installed separately. HamMail does not ship the ionlink binary.",
		Body:    hammail.IonLinkLicense,
	}}
	for _, c := range displayComponents(parseComponents(hammail.IonLinkThirdPartyLicenses)) {
		if c.Name == "Go" {
			c.Version = "with Go"
		}
		out = append(out, c)
	}
	return out
}

// GardopFullText returns gardop's LICENSE and the gardop sections from
// HamMail's THIRD_PARTY_LICENSES.
func GardopFullText() string {
	var b strings.Builder
	b.WriteString(hammail.GardopLicense)
	if !strings.HasSuffix(hammail.GardopLicense, "\n") {
		b.WriteByte('\n')
	}
	for _, c := range GardopAboutComponents() {
		if c.Name == "gardop" {
			continue
		}
		b.WriteByte('\n')
		b.WriteString(ComponentText(c))
	}
	return b.String()
}

// IonLinkFullText returns IonLink's LICENSE and THIRD_PARTY_LICENSES unchanged.
func IonLinkFullText() string {
	var b strings.Builder
	b.WriteString(hammail.IonLinkLicense)
	if !strings.HasSuffix(hammail.IonLinkLicense, "\n") {
		b.WriteByte('\n')
	}
	b.WriteByte('\n')
	b.WriteString(hammail.IonLinkThirdPartyLicenses)
	if !strings.HasSuffix(hammail.IonLinkThirdPartyLicenses, "\n") {
		b.WriteByte('\n')
	}
	return b.String()
}
