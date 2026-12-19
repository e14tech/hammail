# internal/ardop

This package is a patched copy of `github.com/la5nta/wl2k-go/transport/ardop` from wl2k-go v1.0.2.

Copyright 2015-2026 Martin Hebnes Pedersen (LA5NTA) and contributors.
Licensed under the MIT License; see `LICENSE`.

HamMail keeps this local copy so an in-flight ARDOP dial can be cancelled without the upstream `panic: send on closed channel` race. The rest of wl2k-go (`fbb`, `transport`, `telnet`) remains the published `github.com/la5nta/wl2k-go v1.0.2` module.

HamMail changes relative to upstream v1.0.2:

- Makes broadcaster send/register/close safe after shutdown
- Stops closing command channels that other goroutines still send on; shutdown is signaled with `closedCh`
- Serializes TNC state used by the control loop and dialer
- Always finishes `Close()` even if the TNC does not answer `LISTEN`/`DISCONNECT`
- Adds `TNC.Interrupt()` so a silent or dropped TNC can be unblocked by closing the host sockets
