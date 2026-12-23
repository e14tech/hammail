// Command hammail is a native Qt 6 Winlink mailbox.
package main

import (
	"fmt"
	"os"

	qt "github.com/mappu/miqt/qt6"

	"github.com/e14tech/hammail/internal/licenses"
	"github.com/e14tech/hammail/internal/ui"
	"github.com/e14tech/hammail/internal/version"
)

func main() {
	if wantsFlag(os.Args[1:], "--version", "-version") {
		fmt.Print(licenses.FormatVersion(version.String()))
		return
	}
	if wantsFlag(os.Args[1:], "--licenses", "-licenses") {
		fmt.Print(licenses.FormatLicenses(version.String()))
		return
	}

	qt.QCoreApplication_SetOrganizationName("e14tech")
	qt.QCoreApplication_SetApplicationName("hammail")
	qt.NewQApplication(os.Args)

	app, err := ui.New()
	if err != nil {
		fmt.Fprintf(os.Stderr, "hammail: %v\n", err)
		os.Exit(1)
	}
	app.Show()
	qt.QApplication_Exec()
}

func wantsFlag(args []string, names ...string) bool {
	for _, arg := range args {
		for _, name := range names {
			if arg == name {
				return true
			}
		}
	}
	return false
}
