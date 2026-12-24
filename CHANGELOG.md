# Changelog

## 0.6.3

- Fix the TNC waterfall staying blank with gardop. HamMail now recognises Go-style help that prints flags with one dash, so a managed gardop is started with `--status-json` and `--fft-hz` and the status and spectrum lines reach the monitor.
- Sort the Connect station table by the real values in each column, including band order, distance, reliability, and path quality by the reliability underneath. Rows with no estimate stay at the bottom, and the sort dropdown and column headers share one sort.
- Give the Connect window more of the station list, size the Distance column to its contents, remember the window size, keep `Refresh List & Solar` readable, and label the band and sort dropdowns.
- Keep the About window from jumping when switching between the HamMail, gardop, and IonLink tabs.
- Sort mailbox Date and Size by the real date and byte count, and keep the same message open after a sort.
- Keep IonLink PTT, busy, SNR, gear, and connection state until a later line changes them. Show a dash for anything IonLink has not reported, light the TNC monitor from that state, and stop repeating the same status line in the session log.

## 0.6.2

- Fix outgoing Telnet, ARDOP, and IonLink connects that hung after the CMS greeting. HamMail is the calling station, so it now answers the B2F handshake and sends the `;PR:` secure-login reply instead of waiting as session master.
- Replace the **ARDOP / gardop**, **gardop companion TNC**, and **IonLink TNC** Settings sections with one **Radio Audio** section and one shared Audio Input and Audio Output. Bandwidth moves to the radio Connect window.
- Hide advanced modem keys in Settings while continuing to honor values already saved in `config.json`. Saving Settings does not reset those keys. HamMail finds `gardop` and `ionlink` next to its own binary, then on `PATH`, and reports a clear error when the needed binary is missing.
- Make Rig Control the only rig setup. A launched gardop or IonLink keys the radio when **PTT via rig** is on. HamMail keys only an external ARDOP TNC, and still sends a final unkey after the modem exits. Released IonLink cannot key through Hamlib unless it advertises `--rigctld-addr`.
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
