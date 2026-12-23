package licenses

import (
	_ "embed"
	"strings"
)

// Companion license files copied unchanged from the pinned helper-program
// commits used by HamMail's About window. The release bundle copies gardop's
// files from the same checkout it builds gardop from.

//go:embed companion/gardop/LICENSE
var gardopLicenseText string

//go:embed companion/gardop/THIRD_PARTY_LICENSES
var gardopThirdPartyText string

//go:embed companion/gardop/gomod.txt
var gardopGoModText string

//go:embed companion/ionlink/LICENSE
var ionlinkLicenseText string

//go:embed companion/ionlink/THIRD_PARTY_LICENSES
var ionlinkThirdPartyText string

//go:embed companion/ionlink/gomod.txt
var ionlinkGoModText string

// GardopLicenseText returns gardop's LICENSE, copied unchanged.
func GardopLicenseText() string { return gardopLicenseText }

// GardopThirdPartyText returns gardop's THIRD_PARTY_LICENSES, copied unchanged.
func GardopThirdPartyText() string { return gardopThirdPartyText }

// IonLinkLicenseText returns IonLink's LICENSE, copied unchanged.
func IonLinkLicenseText() string { return ionlinkLicenseText }

// IonLinkThirdPartyText returns IonLink's THIRD_PARTY_LICENSES, copied unchanged.
func IonLinkThirdPartyText() string { return ionlinkThirdPartyText }

// GardopShortComponents is the short gardop list: Go, malgo, miniaudio.
func GardopShortComponents() []Component {
	return companionShort(gardopThirdPartyText, gardopGoModText)
}

// IonLinkShortComponents is the short IonLink list: Go, compress, malgo, miniaudio.
func IonLinkShortComponents() []Component {
	return companionShort(ionlinkThirdPartyText, ionlinkGoModText)
}

// GardopFullText returns gardop's LICENSE and THIRD_PARTY_LICENSES unchanged.
func GardopFullText() string {
	return joinLicenseTexts(gardopLicenseText, gardopThirdPartyText)
}

// IonLinkFullText returns IonLink's LICENSE and THIRD_PARTY_LICENSES unchanged.
func IonLinkFullText() string {
	return joinLicenseTexts(ionlinkLicenseText, ionlinkThirdPartyText)
}

func companionShort(thirdParty, goMod string) []Component {
	all := displayComponents(parseComponents(thirdParty))
	byName := make(map[string]Component, len(all))
	var goComp Component
	var miniaudio Component
	for _, c := range all {
		byName[c.Name] = c
		if c.Name == "Go" || strings.HasPrefix(c.Name, "Go runtime") {
			goComp = c
			goComp.Name = "Go"
			if goComp.Version == "runtime" || goComp.Version == "" || strings.HasPrefix(goComp.Version, "Go ") {
				goComp.Version = "with Go"
			}
		}
		if c.Name == "miniaudio" {
			miniaudio = c
		}
	}
	var out []Component
	if goComp.Name != "" {
		out = append(out, goComp)
	}
	for _, req := range goModRequires(goMod) {
		c, ok := byName[req.path]
		if !ok {
			c = Component{Name: req.path, Version: req.version}
		} else {
			c.Version = req.version
		}
		out = append(out, c)
	}
	if miniaudio.Name != "" {
		out = append(out, miniaudio)
	}
	return out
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
