// Command hammail is a native Qt 6 Winlink mailbox.
package main

import (
	"fmt"
	"os"

	qt "github.com/mappu/miqt/qt6"

	"github.com/e14tech/hammail/internal/ui"
	"github.com/e14tech/hammail/internal/version"
)

func main() {
	if wantsVersion(os.Args[1:]) {
		fmt.Println("hammail " + version.String())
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

func wantsVersion(args []string) bool {
	for _, arg := range args {
		if arg == "--version" || arg == "-version" {
			return true
		}
	}
	return false
}
