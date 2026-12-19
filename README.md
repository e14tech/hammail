# HamMail

HamMail is a standalone, cross-platform native desktop Winlink mailbox. Version 0.3 keeps the classic three-pane mailbox, Telnet CMS exchange, ARDOP radio sessions, rig control, and RMS gateway picker, and adds an HF propagation estimator for path reliability.

It is a Qt 6 GUI application written in Go. Mailbox, configuration, session, rig, RMS list, and propagation logic live in packages that can be unit-tested without a display server. The Qt UI itself needs Qt 6 development files.

## Architecture

- **Go** application logic (`internal/config`, `internal/mailstore`, `internal/session`, `internal/rig`, `internal/rmslist`, `internal/prop`)
- **[wl2k-go](https://github.com/la5nta/wl2k-go)** as a library for the Winlink B2F protocol, Telnet transport, ARDOP TNC host protocol, and Pat-compatible mailbox directories (`in`, `out`, `sent`, `archive`)
- **[miqt](https://github.com/mappu/miqt)** Qt 6 bindings (`github.com/mappu/miqt/qt6`) for the native desktop UI

HamMail talks to `wl2k-go` directly. It has no runtime dependency on `pat` or `pat http`.

Winlink sessions run on a background goroutine. Qt widget updates are marshalled onto the GUI thread with `github.com/mappu/miqt/qt6/mainthread`.

The session layer dials through a small `Dialer` interface. Telnet CMS and ARDOP both use that path.

The default HF path model is a standard-library-only estimator in `internal/prop`. Optional `voacapl` support is used only when that program is installed and selected in Settings.

## Requirements

- Go 1.24 or later
- A C++ toolchain with CGO enabled
- Qt 6.4 or later development files (`Qt6Core`, `Qt6Gui`, `Qt6Widgets`)
- `pkg-config`
- For ARDOP: a running ARDOP TNC such as [`ardopcf`](https://github.com/pflarue/ardop) (Linux) or [`gardop`](https://github.com/pflarue/gardop) (macOS/Linux/FreeBSD), listening on the standard host TCP ports
- Optional rig control: Hamlib `rigctld`, or an XML-RPC server such as `flrig` or `wfview`
- Optional HF prediction: [`voacapl`](https://github.com/jawatson/voacapl) plus an `itshfbc` data directory

## Build

From the repository root:

```bash
go build -o hammail ./cmd/hammail
```

Pure-Go packages can be tested without Qt:

```bash
go test -race ./internal/config/... ./internal/mailstore/... ./internal/session/... ./internal/rig/... ./internal/rmslist/... ./internal/prop/...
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

Install Go, Qt 6, and `pkg-config` with Homebrew:

```bash
brew install go qtbase pkg-config
export PKG_CONFIG_PATH="$(brew --prefix qtbase)/lib/pkgconfig:${PKG_CONFIG_PATH}"
go build -o hammail ./cmd/hammail
```

If Homebrew installs Qt as `qt` rather than `qtbase`, use `$(brew --prefix qt)/lib/pkgconfig` instead.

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
3. Compose a message and **Post to Outbox**.
4. Select **Connect (Telnet)** to exchange mail with the Winlink CMS, or **Connect (ARDOP)** to reach an RMS gateway over the radio.

Unread messages appear in bold with a `●` indicator. Opening a message marks it read and updates the folder count immediately. Use **Mark Unread** / **Mark Read** in the action bar, the Message menu, or the message-list context menu to toggle the flag later.

On Linux, FreeBSD, and Windows the window shows both the menu bar and a toolbar. On macOS the native menu bar is used instead of the in-window toolbar, and **Settings...** / **Quit** use the standard macOS application-menu roles (`Cmd+,` and `Cmd+Q`).

Configuration is stored at `os.UserConfigDir()/hammail/config.json` with mode `0600`. The default mailbox is `os.UserConfigDir()/hammail/mailbox`. The RMS gateway cache is `os.UserConfigDir()/hammail/rmslist.json`. The NOAA solar cache is `os.UserConfigDir()/hammail/solar.json`.

The default CMS Telnet target is `cms-z.winlink.org:8772`, Winlink's development/test CMS, until HamMail is registered for production `server.winlink.org`. An optional Telnet address override is available in Settings. A previously saved Telnet address is kept as-is.

## Telnet CMS

**Connect (Telnet)** opens a B2F session to the configured CMS. This path does not use the radio, ARDOP TNC, or rig control.

## ARDOP

Start `ardopcf` or `gardop` so the TNC is listening on the ARDOP host protocol (control `127.0.0.1:8515`, data `8516` by default). HamMail uses `wl2k-go`'s ARDOP transport over that TCP protocol.

In **Settings**:

- **TNC Address**: ARDOP control host/port (default `127.0.0.1:8515`)
- **ARQ Bandwidth**: `200MAX`, `500MAX`, `1000MAX`, or `2000MAX`
- **CW ID**: ask the TNC to send a CW ID
- **HF Propagation**: `Built-in (Go)` (default) or `voacapl (if installed)`

**Connect (ARDOP)** opens the RMS gateway picker:

- Searchable table of public ARDOP RMS channels (Callsign, Dial Freq, Band, Mode/BW, Grid, Distance, Bearing, Reliability %, Path Quality)
- Band filter, sort by Reliability / Distance / Frequency / Callsign, and **Refresh List & Solar**
- Current cached solar flux (`SFI`, optional `Kp`, cache age, and an offline indicator) in the dialog header
- Manual target callsign and dial frequency (kHz) for offline use or a direct peer/gateway connect
- **Connect** starts the ARDOP session in the live Session dialog

HamMail downloads Winlink's public ARDOP RMS listing, caches it locally, and falls back to that cache when the network is unavailable. Distance and bearing are computed from your configured grid square with Maidenhead conversion, Haversine distance, and initial azimuth.

Path Quality is color-coded **Good** (green, reliability ≥ 60%), **Fair** (amber, 30–59%), or **Poor** (red, < 30%). Hover a Reliability or Path Quality cell to see estimated SNR, MUF, and a short reason such as `Good F2 path`, `Skip zone`, `Daytime D-layer absorption`, or `Above MUF`. The picker defaults to sorting by reliability so the most promising channels rise to the top.

If rig control is enabled and a dial frequency is available, HamMail QSYs the radio before the ARDOP connect.

## HF propagation estimator

`internal/prop` estimates whether a given RMS channel is likely to support an ARDOP path right now. Inputs are the operator grid, gateway grid, dial frequency, UTC time, and solar conditions (`SFI`, derived `SSN`, and `Kp` when available).

Solar data comes from NOAA SWPC public JSON:

- 10.7 cm flux: `https://services.swpc.noaa.gov/json/f107_cm_flux.json`, with fallback to `https://services.swpc.noaa.gov/products/summary/10cm-flux.json`
- Planetary K-index: `https://services.swpc.noaa.gov/json/planetary_k_index_1m.json`, with fallback to `https://services.swpc.noaa.gov/products/noaa-planetary-k-index.json`

HamMail caches the latest successful fetch in `solar.json`. If the network is down, it reuses that cache and shows the cache age plus an offline indicator. If neither the network nor a cache is available, it uses a default SFI of 120.

`SSN` is estimated as `max(0, (SFI - 63.7) / 0.727)`. When `Kp >= 5`, F2 MUF is depressed, more strongly on higher-latitude paths.

The built-in model walks the great-circle path:

- Single-hop paths (< ~3750 km) use the path midpoint as the ionospheric control point. Longer paths use two control points about 2000 km from each end and take the minimum MUF.
- Solar zenith angle at each control point drives day / twilight / night behavior, with gradual post-sunset F2 decay and a pre-dawn minimum near 04:00–05:00 local solar time.
- Oblique MUF is derived from estimated `foF2` and hop geometry. `FOT ≈ 0.85 × MUF` is treated as the reliable ceiling, with a smooth rolloff above MUF.
- Short-range 20m–10m paths can fall in the skip zone. 80m/40m paths also model ground wave (< ~75 km) and NVIS when the frequency is below `foF2`.
- Daytime D-layer absorption scales as `cos(χ) / (f + 1.4 MHz)^2` and vanishes at night. Higher bands take a nighttime F2-collapse penalty when the path is dark.
- Estimated SNR margin is mapped through a normal CDF (about 9 dB HF fading sigma) to a 0–100% reliability.

If **Settings → HF Propagation** is set to `voacapl (if installed)` and `voacapl` plus an `itshfbc` directory are found (`$ITSHFBC`, `~/itshfbc`, `/usr/share/itshfbc`, or `/usr/local/share/itshfbc`), HamMail runs VOACAP for each path. Any missing binary, data directory, timeout, or parse failure falls back to the built-in estimator.

These numbers are operating aids for channel selection. They are not a substitute for listening on frequency or for a full VOACAP study.

## Rig control

**Settings → Rig Control** selects how HamMail talks to the radio:

- **None**: no CAT control. Use this with VOX, or when the TNC manages PTT itself.
- **rigctld**: Hamlib TCP protocol, default `127.0.0.1:4532`
- **XML-RPC**: XML-RPC over HTTP, default `http://127.0.0.1:12345`. Any compatible endpoint URL can be entered, including `flrig` and `wfview`.

**PTT via rig** sends PTT on and off through the selected rig controller during the ARDOP session. Leave it off when the TNC, a sound-card interface, or VOX already keys the radio.

## Mailbox layout

Messages are stored as `.b2f` files in the same directory layout used by Pat and other `wl2k-go` clients:

```
mailbox/
  in/
  out/
  sent/
  archive/
```

## License

BSD 3-Clause. See [LICENSE](LICENSE).

Copyright 2026 Josh Ernzen / e14tech.
