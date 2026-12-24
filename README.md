# HamMail

HamMail is a standalone, cross-platform native desktop Winlink mailbox. Version 0.6.2 keeps ARDOP sessions on the companion `gardop` TNC, uses the calling-station B2F role for every outgoing connect, and limits Settings radio setup to audio devices and Rig Control.

It is a Qt 6 GUI application written in Go. Mailbox, configuration, session, rig, RMS list, propagation, IonLink, and managed-TNC logic live in packages that can be unit-tested without a display server. The Qt UI itself needs Qt 6 development files.

## Architecture

- **Go** application logic (`internal/audio`, `internal/config`, `internal/mailstore`, `internal/session`, `internal/rig`, `internal/rmslist`, `internal/prop`, `internal/ionlink`, `internal/tnc`, `internal/telemetry`, `internal/version`). Rig control uses Hamlib's `rigctld` TCP protocol and can supervise a local `rigctld` process; it does not use CGO `libhamlib`.
- **Companion `gardop` binary** shipped next to `hammail`. HamMail launches that separate executable for managed ARDOP; `gardop` is never compiled into the HamMail binary.
- **[wl2k-go](https://github.com/la5nta/wl2k-go)** as a library for the Winlink B2F protocol, Telnet transport, ARDOP TNC host protocol, and Pat-compatible mailbox directories (`in`, `out`, `sent`, `archive`)
- **[miqt](https://github.com/mappu/miqt)** Qt 6 bindings (`github.com/mappu/miqt/qt6`) for the native desktop UI

HamMail talks to `wl2k-go` directly. It has no runtime dependency on `pat` or `pat http`.

Winlink sessions run on a background goroutine. Qt widget updates are marshalled onto the GUI thread with `github.com/mappu/miqt/qt6/mainthread`.

The session layer dials through a small `Dialer` interface. Telnet CMS, ARDOP/gardop, and IonLink all use that path.

The default HF path model is a standard-library-only estimator in `internal/prop`. Optional `voacapl` support is used only when that program is installed and selected in Settings.

## Requirements

- Go 1.24 or later
- A C++ toolchain with CGO enabled
- Qt 6.4 or later development files (`Qt6Core`, `Qt6Gui`, `Qt6Widgets`)
- `pkg-config`
- For ARDOP: the companion [`gardop`](https://github.com/e14tech/gardop) v0.4.0 binary shipped next to `hammail`, then `gardop` on `PATH`
- For IonLink: [`ionlink`](https://github.com/e14tech/ionlink) next to `hammail`, then `ionlink` on `PATH`. New installs auto-launch it. An existing config that left auto-launch off keeps using an already-running TNC on command port `8300` and data port `8301`
- Optional rig control: Hamlib `rigctld` (HamMail can auto-launch and manage a local daemon), an already-running external `rigctld`, or an XML-RPC server such as `flrig` or `wfview`
- Optional HF prediction: [`voacapl`](https://github.com/jawatson/voacapl) plus an `itshfbc` data directory

## Build

From the repository root:

```bash
go build -o hammail ./cmd/hammail
```

Release bundles build `hammail` and the companion `gardop` binary side by side:

```bash
make bundle
# or
./scripts/bundle-release.sh
```

`make gardop` clones [`e14tech/gardop`](https://github.com/e14tech/gardop) at commit `b70368cee5ed66edf10302acb961d4f0062f87e2b742d456a8151c5f85eaa6f5` when a sibling checkout is not present, then writes `dist/gardop` next to `dist/hammail`. Keep both files in the same directory so HamMail can find the companion TNC.

The archive `hammail-<version>-companion.tar.gz` contains `hammail`, `gardop`, `LICENSE`, `THIRD_PARTY_LICENSES`, `LICENSE.gardop`, and `THIRD_PARTY_LICENSES.gardop` in the archive root. Both `make bundle` and `scripts/bundle-release.sh` require the built gardop `LICENSE` to match `LICENSE.gardop`. They ship `THIRD_PARTY_LICENSES.gardop` from the source tree that was built. If that file differs from the repo copy, a default clone fails, while `GARDOP_SRC` or a sibling checkout warns and still ships the source-tree file. The bundle does not ship IonLink.

The About dialog, `--version`, Winlink session identification, and HTTP User-Agent strings all use the same version helper. `hammail --version` keeps its first line as `hammail <version>`, then prints the copyright, `License: BSD-3-Clause`, and a short Built with table of Go, the go.mod modules, and Qt 6. `hammail --licenses` prints the complete table and the full license texts. Help → About HamMail shows the HamMail credit and a short list of main components, with tabs for gardop (shipped in the bundle) and IonLink (installed separately). **Show all components** reveals the complete list, and selecting a component shows its license text. A local `go build` from a checkout reports `0.6.2`. Tagged module builds use `runtime/debug.ReadBuildInfo()`. Release builds can stamp a version with:

```bash
go build -ldflags "-X github.com/e14tech/hammail/internal/version.buildVersion=0.6.2" -o hammail ./cmd/hammail
```

Pure-Go packages can be tested without Qt:

```bash
go test -race ./internal/audio/... ./internal/config/... ./internal/licenses/... ./internal/mailstore/... ./internal/session/... ./internal/rig/... ./internal/rmslist/... ./internal/prop/... ./internal/ionlink/... ./internal/tnc/... ./internal/telemetry/... ./internal/version/...
```

### Linux

Debian / Ubuntu:

```bash
sudo apt install golang-go qt6-base-dev pkg-config build-essential libhamlib-utils
go build -o hammail ./cmd/hammail
```

Use a current Go toolchain if the distribution package is older than 1.24.

Fedora:

```bash
sudo dnf install golang qt6-qtbase-devel pkgconf gcc-c++ hamlib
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
brew install go qtbase pkg-config hamlib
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
4. Select **Connect (Telnet)** to exchange mail with the Winlink CMS, **Connect (ARDOP)** to reach an RMS gateway over the companion gardop TNC, or **Connect (IonLink)** to run the same B2F session over IonLink.

Unread messages appear in bold with a `●` indicator. Opening a message marks it read and updates the folder count immediately. Use **Mark Unread** / **Mark Read** in the action bar, the Message menu, or the message-list context menu to toggle the flag later.

On Linux, FreeBSD, and Windows the window shows both the menu bar and a toolbar. On macOS the native menu bar is used instead of the in-window toolbar, and **Settings...** / **Quit** use the standard macOS application-menu roles (`Cmd+,` and `Cmd+Q`).

Configuration is stored at `os.UserConfigDir()/hammail/config.json` with mode `0600`. The default mailbox is `os.UserConfigDir()/hammail/mailbox`. The RMS gateway cache is `os.UserConfigDir()/hammail/rmslist.json`. The NOAA solar cache is `os.UserConfigDir()/hammail/solar.json`.

The default CMS Telnet target is `cms-z.winlink.org:8772`, Winlink's development/test CMS, until HamMail is registered for production `server.winlink.org`. An optional Telnet address override is available in Settings. A previously saved Telnet address is kept as-is.

## Telnet CMS

**Connect (Telnet)** opens a B2F session to the configured CMS. This path does not use the radio, ARDOP TNC, IonLink, or rig control.

## ARDOP and gardop

ARDOP sessions always launch the companion `gardop` binary. HamMail looks for `gardop` (`gardop.exe` on Windows) in the same directory as the `hammail` executable, then falls back to `gardop` on `PATH`. A saved `gardop_path` in the config file can still point at another `gardop` build. Telnet CMS and IonLink are unchanged.

In **Settings → Radio Audio**:

- One **Audio Input** and one **Audio Output**, each with **Refresh**. Both gardop and IonLink use that pair. Device lists come from the modem `--list-audio` output. HamMail stores the stable device name rather than a malgo integer index. Existing configs that still contain an integer index or `default` continue to load.
- If a saved config has different devices for the two modems, both stay in use until you pick one pair, and Settings shows that they differ.

Bandwidth is chosen in the radio Connect window for the selected transport. ARDOP offers `200MAX`, `500MAX`, `1000MAX`, and `2000MAX`. IonLink offers `500` and `2300`. The control defaults to the saved or default value.

Managed gardop is started with:

```bash
gardop --port 8515 --call N0CALL --grid FN31 --audio auto --rig none --tx-delay-ms 100 --status-json --fft-hz 12
```

Optional `--rx-device`, `--tx-device`, and `--status-addr` are added when those saved values are set. When HamMail launches gardop and **PTT via rig** is on, gardop is started with `--rig rigctld` or `--rig flrig` and the Rig Control address, and gardop keys the radio. HamMail does not also key from gardop PTT lines, except that a `FAULT audio transmit` line causes an unkey. If an ARDOP TNC is already listening and `gardop_managed` is false, HamMail uses that TNC and keys from its PTT lines. If `gardop_managed` is true and the port is already open, Connect stops with a message that another TNC is using the port. Saved audio device names are passed to gardop as `--rx-device` / `--tx-device`. If a saved value is a legacy integer index, HamMail maps it to the current live device name before launch so a reboot or USB reordering does not silently select a different sound card. If a custom `gardop` build does not advertise `--status-json`, `--status-addr`, or `--fft-hz`, HamMail omits the unsupported flags and continues. HamMail waits until the command port accepts TCP, reads NDJSON telemetry from gardop stdout, logs gardop stderr into the Session dialog, and stops the process on disconnect or application exit. If `gardop` is missing next to `hammail` and on `PATH`, Connect reports that the gardop binary was not found.

The shared telemetry schema is newline-delimited JSON:

- `{"type":"status","state":"DISC|ISS|IRS|FEC|BUSY","ptt":bool,"busy":bool,"mycall":"","remote":"","mode":"","snr_db":0.0,"quality":0,"rx_level":0.0,"tx_bps":0,"rx_bps":0,"ts":unix_ms}`
- `{"type":"frame","dir":"tx|rx","frame":"...","detail":"...","ts":unix_ms}`
- `{"type":"fft","min_hz":300,"max_hz":2800,"bins":[...],"ts":unix_ms}`

The Connect window includes a Winlink-style **TNC Monitor** with a live FFT waterfall (300–2800 Hz), PTT/BUSY LEDs, state, callsign, mode, SNR, quality, RX level, TX/RX bps, and a compact frame log. Use **TNC Monitor** to hide the panel or **Pop Out** to keep it visible during the session.

**Connect (ARDOP)** opens the RMS gateway picker. The transport selector can switch between **gardop (ARDOP)** and **IonLink**:

- Searchable table of public ARDOP RMS channels (Callsign, Dial Freq, Band, Mode/BW, Grid, Distance, Bearing, Reliability %, Path Quality)
- Band filter, sort by Reliability / Distance / Frequency / Callsign, and **Refresh List & Solar**
- Current cached solar flux (`SFI`, optional `Kp`, cache age, and an offline indicator) in the dialog header
- Manual target callsign and dial frequency (kHz) for offline use or a direct peer/gateway connect
- **Connect** starts the selected radio session in the live Session dialog
- If the session fails, is aborted, or is cancelled, closing the Session dialog reopens the Connect picker with the previous transport, filters, and gateway selection so another RMS channel can be tried immediately. A successful exchange still returns to the mailbox.

HamMail downloads Winlink's public ARDOP RMS listing, caches it locally, and falls back to that cache when the network is unavailable. Distance and bearing are computed from your configured grid square with Maidenhead conversion, Haversine distance, and initial azimuth.

Path Quality is color-coded **Good** (green, reliability ≥ 60%), **Fair** (amber, 30–59%), or **Poor** (red, < 30%). Hover a Reliability or Path Quality cell to see estimated SNR, MUF, and a short reason such as `Good F2 path`, `Skip zone`, `Daytime D-layer absorption`, or `Above MUF`. The picker defaults to sorting by reliability so the most promising channels rise to the top.

If rig control is enabled and a dial frequency is available, HamMail QSYs the radio before the ARDOP or IonLink connect.

## IonLink

HamMail includes a pure-Go IonLink TCP TNC client. Winlink B2F sessions run directly over the IonLink data port after the command-port handshake.

The host protocol matches [IonLink SPEC.md](https://github.com/e14tech/ionlink/blob/main/SPEC.md):

- Command port, default `127.0.0.1:8300`: ASCII lines terminated by CR, LF, or CRLF
- Commands: `VERSION`, `MYCALL <call>`, `BW500`, `BW2300`, `LISTEN ON|OFF`, `CONNECT <src> <dst>`, `DISCONNECT`, `PING`, `ABORT`
- Successful commands other than `VERSION` reply `OK`; unknown commands reply `ERR UNKNOWN`
- Asynchronous status: `CONNECTED <call>`, `DISCONNECTED`, `PTT ON|OFF`, `BUFFER <n>`, `SNR <dB>`, `GEAR <0..8>`. Unknown future telemetry lines are ignored
- Data port, default command port + 1 (`8301`): raw bidirectional payload bytes once `CONNECTED`

On a loopback address, HamMail uses an IonLink TNC that is already listening, or launches `ionlink` next to the `hammail` executable, then on `PATH`. A non-loopback address is connect-only. Launch is `ionlink --port <n> --call <call> --bw <500|2300>` plus `--in-dev` / `--out-dev` when a Radio Audio device is saved. Live audio is ionlink's default, so HamMail does not pass an extra `--audio` flag. Saved extra flags from the config file are still appended, and a saved `--ptt-mode` wins. If `ionlink` is missing, Connect reports that the ionlink binary was not found. When **PTT via rig** is on and Rig Control is XML-RPC, HamMail passes `--ptt-mode xmlrpc --xmlrpc-url`. Released IonLink has no Hamlib mode unless the binary advertises `--rigctld-addr`; otherwise the session log says this IonLink cannot key through Hamlib yet and the radio needs VOX. HamMail never keys from IonLink `PTT ON/OFF` lines.

**Connect (IonLink)** uses the same gateway picker and Session dialog as ARDOP. During the session HamMail shows live SNR, gear, PTT, and buffer telemetry from the TNC.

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
- **Hamlib (Managed)**: fldigi-style local rig setup. HamMail launches and supervises `rigctld` for you.
- **Hamlib (External rigctld)**: Hamlib TCP protocol to an already-running daemon, default `127.0.0.1:4532`. Previously saved `rigctld` configs continue to use this mode.
- **XML-RPC (flrig / generic)**: XML-RPC over HTTP, default `http://127.0.0.1:12345`. Any compatible endpoint URL can be entered, including `flrig` and `wfview`.

**PTT via rig** lets the launched modem, or HamMail for an external ARDOP TNC, key the radio through Rig Control during ARDOP and IonLink sessions. Leave it off when a sound-card interface or VOX already keys the radio. Tuning can still use Rig Control while PTT via rig is off. Managed Hamlib with PTT Method None counts as off. After the modem exits, HamMail sends a final unkey. If that unkey fails, the session log and window say the radio may still be transmitting. Older configs that keyed the radio from `gardop_rig` are migrated into Rig Control with PTT enabled, including `flrig` and `xmlrpc` values. An unknown `gardop_rig` value does not turn PTT on.

### Hamlib (Managed)

Managed Hamlib needs the Hamlib utilities installed so `rigctld` is on `PATH` (or set an explicit binary path). HamMail talks to that daemon over TCP and does not link `libhamlib`.

In **Settings → Rig Control → Hamlib (Managed)**:

- **Filter** / **Rig Model**: searchable list populated from `rigctld --list` (model ID, manufacturer, and model name)
- **Model ID**: numeric fallback if `rigctld` is not installed yet, or if you prefer to type the Hamlib ID
- **Serial Device**: auto-detected ports (`/dev/serial/by-id/*`, `/dev/ttyUSB*`, and `/dev/ttyACM*` on Linux; `/dev/cu.*` on macOS), editable for custom paths, with **Refresh**
- **Baud Rate**: `Default`, `1200`, `2400`, `4800`, `9600`, `19200`, `38400`, `57600`, `115200`, or a typed value
- **PTT Method**: `CAT (Rig)`, `RTS`, `DTR`, or `None`
- **PTT Port**: optional separate PTT device; leave blank to use the CAT port
- **rigctld Path**: default `rigctld` on `PATH`
- **TCP Port**: default `4532`; the managed daemon listens on `127.0.0.1` only
- **Extra Arguments**: optional additional `rigctld` flags
- **Initialize**: starts or restarts the managed daemon, connects with HamMail's existing rigctld TCP client, and queries frequency and mode

HamMail starts managed `rigctld` when the application launches with this mode saved, restarts it when those settings change, and stops it when you switch away from Managed Hamlib or quit. If `rigctld` is missing, Settings and the status bar report that Hamlib needs to be installed.

A typical managed launch looks like:

```bash
rigctld -m 3073 -t 4532 -T 127.0.0.1 -r /dev/ttyUSB0 -s 115200 -P RIG
```

## Advanced config file keys

These keys stay in `config.json` and keep working. Settings no longer shows them, and saving Settings does not reset a value already in the file.

| Key | Default | Meaning |
| --- | --- | --- |
| `ardop_address` | `127.0.0.1:8515` | gardop command host/port |
| `ardop_bandwidth` | `2000MAX` | Last ARDOP bandwidth chosen in Connect |
| `ardop_cwid` | `false` | Ask gardop to send a CW ID |
| `gardop_managed` | `true` | Launch gardop unless a saved false uses an already-listening ARDOP TNC |
| `gardop_path` | `gardop` | Override path; a missing saved path falls back to the copy next to `hammail`, then `PATH` |
| `gardop_audio` | `auto` | gardop `--audio` backend |
| `gardop_tx_delay_ms` | `100` | gardop PTT lead-in before the ARDOP leader |
| `gardop_status_addr` | empty | Optional NDJSON telemetry TCP address |
| `gardop_rig` / `gardop_rig_addr` | `none` | Legacy gardop keying; migrated into Rig Control on load |
| `ionlink_address` | `127.0.0.1:8300` | IonLink command host/port |
| `ionlink_bandwidth` | `2300` | Last IonLink bandwidth chosen in Connect |
| `ionlink_managed` | ignored | Read so old files load. HamMail launches IonLink unless one is already listening. The key is not written back. |
| `ionlink_path` | `ionlink` | Override path; otherwise companion next to `hammail`, then `PATH` |
| `ionlink_flags` | empty | Extra ionlink flags appended at launch |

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

Third-party components compiled into HamMail or shipped in the release bundle are listed in [THIRD_PARTY_LICENSES](THIRD_PARTY_LICENSES).

Copyright 2026 Josh Ernzen / e14tech.
