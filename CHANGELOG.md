# Changelog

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
