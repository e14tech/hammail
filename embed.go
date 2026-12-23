// Package hammail embeds the license files that the About window, notices,
// and documentation all read from the repository root.
package hammail

import _ "embed"

// License is the HamMail BSD-3-Clause license.
//
//go:embed LICENSE
var License string

// ThirdPartyLicenses is the HamMail third-party notice file.
//
//go:embed THIRD_PARTY_LICENSES
var ThirdPartyLicenses string

// GoMod is the module file used to check compiled dependencies.
//
//go:embed go.mod
var GoMod string

// GardopLicense is gardop's BSD-3-Clause license.
//
//go:embed LICENSE.gardop
var GardopLicense string

// GardopThirdPartyLicenses is gardop's third-party notice file.
//
//go:embed THIRD_PARTY_LICENSES.gardop
var GardopThirdPartyLicenses string

// IonLinkLicense is IonLink's BSD-3-Clause license from ionlink main.
//
//go:embed LICENSE.ionlink
var IonLinkLicense string

// IonLinkThirdPartyLicenses is IonLink's third-party notice file from ionlink main.
//
//go:embed THIRD_PARTY_LICENSES.ionlink
var IonLinkThirdPartyLicenses string
