# Changelog

## 0.6.2

- Fix outgoing Telnet, ARDOP, and IonLink connects that hung after the CMS greeting. HamMail is the calling station, so it now answers the B2F handshake and sends the `;PR:` secure-login reply instead of waiting as session master.
- Replace the **ARDOP / gardop**, **gardop companion TNC**, and **IonLink TNC** Settings sections with one **Radio Audio** section. gardop and IonLink keep separate Audio Input and Audio Output pairs because a shared device name is not unique when two sound cards report the same name. Bandwidth moves to the radio Connect window.
- Hide advanced modem keys in Settings while continuing to honor values already saved in `config.json`. Saving Settings does not reset those keys. HamMail finds `gardop` and `ionlink` next to its own binary, then on `PATH`, and reports a clear error when the needed binary is missing.
- Make Rig Control the only rig setup. Legacy `gardop_rig` values, including `flrig` and `xmlrpc`, migrate into Rig Control with PTT enabled. gardop is launched with `--rig none`, and HamMail releases PTT when an ARDOP session ends or is aborted.
- Add `THIRD_PARTY_LICENSES` and include `LICENSE`, `THIRD_PARTY_LICENSES`, `LICENSE.gardop`, and `THIRD_PARTY_LICENSES.gardop` in the companion release bundle.
- Print a short Built with table from `hammail --version`, add `hammail --licenses` for the complete table and full texts, and replace Help → About HamMail with a resizable window that shows a short component list, a **Show all components** checkbox, the selected license text, gardop and IonLink tabs, and an About Qt button.
- Replace gardop RX/TX device text fields with **Audio Input** and **Audio Output** dropdowns, plus **Refresh**, for both gardop and IonLink. Device lists come from the companion modem `--list-audio` output when available.
- Store stable audio device names in config instead of fragile malgo integer indexes. Existing integer indexes and `default` remain loadable. At launch, names are passed to gardop and ionlink; a legacy integer is mapped to the current live device name so USB reordering or a reboot does not silently select the wrong sound card.

## 0.6.0

- ARDOP sessions always launch the companion `gardop` binary shipped next to `hammail`, then `PATH`. `gardop` stays a separate executable and is never compiled into HamMail. An optional Binary Path override can point at another `gardop` build.
- Drop the External ARDOP / `ardopcf` TNC mode from Settings and the Connect picker. Telnet CMS and IonLink transports are unchanged.
- Launch gardop v0.4.0 with `--status-json` and `--fft-hz 12`, parse the shared NDJSON TNC telemetry schema (`status`, `frame`, `fft`) from stdout, and optionally read the same stream from `--status-addr`. Older custom gardop builds that lack those flags still launch.
- Add a Winlink-style TNC Monitor in the Connect window, with visibility toggle and pop-out: scrolling 300–2800 Hz FFT waterfall, PTT/BUSY LEDs, state/callsign/mode/SNR/quality/RX level/bps, and a compact TX/RX frame log.
- Add Makefile and `scripts/bundle-release.sh` so release bundles build and package `gardop` alongside `hammail`.

## 0.5.2

- Fix ARDOP dial cancel panics and reopen the Connect picker after failed radio sessions.

## 0.5.1

- Resolve HamMail version strings at runtime.

## 0.5.0

- Add fldigi-style managed Hamlib rig control.
