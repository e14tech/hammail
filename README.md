# HamMail

HamMail is a standalone, cross-platform native desktop Winlink mailbox. Version 0.1 provides a classic three-pane mailbox and Winlink CMS exchange over Telnet.

It is a Qt 6 GUI application written in Go. Mailbox, configuration, and session logic live in pure Go packages that can be unit-tested without Qt or a display server.

## Architecture

- **Go** application logic (`internal/config`, `internal/mailstore`, `internal/session`)
- **[wl2k-go](https://github.com/la5nta/wl2k-go)** as a library for the Winlink B2F protocol, Telnet transport, and Pat-compatible mailbox directories (`in`, `out`, `sent`, `archive`)
- **[miqt](https://github.com/mappu/miqt)** Qt 6 bindings (`github.com/mappu/miqt/qt6`) for the native desktop UI

HamMail talks to `wl2k-go` directly. It has no runtime dependency on `pat` or `pat http`.

Winlink Telnet sessions run on a background goroutine. Qt widget updates are marshalled onto the GUI thread with `github.com/mappu/miqt/qt6/mainthread`.

The session layer dials through a small `Dialer` interface so a later release can add radio transports without rewriting exchange handling.

## Requirements

- Go 1.24 or later
- A C++ toolchain with CGO enabled
- Qt 6.4 or later development files (`Qt6Core`, `Qt6Gui`, `Qt6Widgets`)
- `pkg-config`

## Build

From the repository root:

```bash
go build -o hammail ./cmd/hammail
```

Pure-Go packages can be tested without Qt:

```bash
go test -race ./internal/config/... ./internal/mailstore/... ./internal/session/...
```

### Linux

Debian / Ubuntu:

```bash
sudo apt install golang-go qt6-base-dev pkg-config build-essential
go build -o hammail ./cmd/hammail
```

Use a current Go toolchain if the distribution package is older than 1.24.

Fedora:

```bash
sudo dnf install golang qt6-qtbase-devel pkgconf gcc-c++
go build -o hammail ./cmd/hammail
```

Arch Linux:

```bash
sudo pacman -S go qt6-base pkgconf gcc
go build -o hammail ./cmd/hammail
```

Gentoo:

```bash
sudo emerge --ask dev-lang/go dev-qt/qtbase:6 pkgconf
go build -o hammail ./cmd/hammail
```

### FreeBSD

```bash
pkg install go qt6-base pkgconf
go build -o hammail ./cmd/hammail
```

### macOS

Install Go and Qt 6 with Homebrew, then make sure `pkg-config` can find Qt:

```bash
brew install go pkg-config qt
export PKG_CONFIG_PATH="$(brew --prefix qt)/lib/pkgconfig:${PKG_CONFIG_PATH}"
go build -o hammail ./cmd/hammail
```

### Windows

MSYS2 (UCRT64):

```bash
pacman -S mingw-w64-ucrt-x86_64-{go,gcc,pkg-config,qt6-base}
go build -ldflags "-H windowsgui" -o hammail.exe ./cmd/hammail
```

Cross-building with miqt-docker is also supported by the miqt project. See the [miqt README](https://github.com/mappu/miqt) for current Windows images and flags.

## First run

1. Start `hammail`.
2. Open **Settings** and enter your callsign, Winlink password, and Maidenhead grid square.
3. Compose a message and **Post to Outbox**, or select **Connect (Telnet)** to exchange mail with the Winlink CMS.

Configuration is stored at `os.UserConfigDir()/hammail/config.json` with mode `0600`. The default mailbox is `os.UserConfigDir()/hammail/mailbox`.

The default CMS Telnet target is `wl2k-go`'s standard address (`server.winlink.org:8772`). An optional Telnet address override is available in Settings.

## Mailbox layout

Messages are stored as `.b2f` files in the same directory layout used by Pat and other `wl2k-go` clients:

```
mailbox/
  in/
  out/
  sent/
  archive/
```

## v0.2 roadmap

- ARDOP sessions through `ardopcf` on `localhost:8515`
- Rig control through `rigctld` / `flrig`
- Additional radio transports behind the existing session `Dialer` interface

## License

BSD 3-Clause. See [LICENSE](LICENSE).

Copyright 2026 Josh Ernzen / e14tech.
