package licenses

import (
	"strings"

	"github.com/e14tech/hammail"
)

// GardopLicenseText returns gardop's LICENSE, copied unchanged.
func GardopLicenseText() string { return hammail.GardopLicense }

// GardopThirdPartyText returns gardop's THIRD_PARTY_LICENSES, copied unchanged.
func GardopThirdPartyText() string { return hammail.GardopThirdPartyLicenses }

// IonLinkLicenseText returns IonLink's LICENSE from ionlink main.
func IonLinkLicenseText() string { return hammail.IonLinkLicense }

// IonLinkThirdPartyText returns IonLink's THIRD_PARTY_LICENSES from ionlink main.
func IonLinkThirdPartyText() string { return hammail.IonLinkThirdPartyLicenses }

// GardopAboutComponents returns gardop's own license plus every component
// in gardop's THIRD_PARTY_LICENSES.
func GardopAboutComponents() []Component {
	return companionAbout("gardop", "v0.4.0", "Companion TNC shipped next to hammail.", hammail.GardopLicense, hammail.GardopThirdPartyLicenses)
}

// IonLinkAboutComponents returns IonLink's own license plus every component
// in IonLink's THIRD_PARTY_LICENSES from ionlink main.
func IonLinkAboutComponents() []Component {
	return companionAbout("IonLink", "main", "Installed separately. HamMail does not ship the ionlink binary.", hammail.IonLinkLicense, hammail.IonLinkThirdPartyLicenses)
}

// ShortAboutComponents returns the default short list for one About tab.
func ShortAboutComponents(all []Component, names ...string) []Component {
	byName := make(map[string]Component, len(all))
	for _, c := range all {
		byName[c.Name] = c
	}
	var out []Component
	for _, name := range names {
		if c, ok := byName[name]; ok {
			out = append(out, c)
		}
	}
	return out
}

// HamMailShortNames is the default HamMail About list.
func HamMailShortNames() []string {
	return []string{"HamMail", "Go", "github.com/la5nta/wl2k-go", "github.com/mappu/miqt", "github.com/paulrosania/go-charset", "Qt 6"}
}

// GardopShortNames is the default gardop About list.
func GardopShortNames() []string {
	return []string{"gardop", "Go", "github.com/gen2brain/malgo", "miniaudio", "ardopcf"}
}

// IonLinkShortNames is the default IonLink About list.
func IonLinkShortNames() []string {
	return []string{"IonLink", "Go", "github.com/klauspost/compress", "github.com/gen2brain/malgo", "miniaudio"}
}

func companionAbout(name, version, notes, license, thirdParty string) []Component {
	out := []Component{{
		Name:    name,
		Version: version,
		License: "BSD-3-Clause",
		Notes:   notes,
		Body:    license,
	}}
	for _, c := range displayComponents(parseComponents(thirdParty)) {
		if c.Name == "Go" {
			c.Version = "with Go"
		}
		out = append(out, c)
	}
	return out
}

// GardopFullText returns gardop's LICENSE and THIRD_PARTY_LICENSES unchanged.
func GardopFullText() string {
	return joinLicenseTexts(hammail.GardopLicense, hammail.GardopThirdPartyLicenses)
}

// IonLinkFullText returns IonLink's LICENSE and THIRD_PARTY_LICENSES unchanged.
func IonLinkFullText() string {
	return joinLicenseTexts(hammail.IonLinkLicense, hammail.IonLinkThirdPartyLicenses)
}

func joinLicenseTexts(license, thirdParty string) string {
	var b strings.Builder
	b.WriteString(license)
	if !strings.HasSuffix(license, "\n") {
		b.WriteByte('\n')
	}
	b.WriteByte('\n')
	b.WriteString(thirdParty)
	if !strings.HasSuffix(thirdParty, "\n") {
		b.WriteByte('\n')
	}
	return b.String()
}
