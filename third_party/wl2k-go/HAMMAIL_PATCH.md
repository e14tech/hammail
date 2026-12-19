# HamMail patch for wl2k-go v1.0.2

HamMail vendors `github.com/la5nta/wl2k-go@v1.0.2` and patches `transport/ardop` so an in-flight ARDOP dial can be cancelled without panicking.

Upstream v1.0.2 closes the control broadcaster and command channels from `TNC.Close()` while `runControlLoop`, `Abort()`, and `DialBandwidth()` may still be sending. That produced `panic: send on closed channel` when HamMail cancelled a managed `gardop` dial.

The patch:

- Makes broadcaster send/register/close safe after shutdown
- Stops closing command channels that other goroutines still send on; shutdown is signaled with `closedCh`
- Serializes TNC state used by the control loop and dialer
- Always finishes `Close()` even if the TNC does not answer `LISTEN`/`DISCONNECT`
- Adds `TNC.Interrupt()` so a silent or dropped TNC can be unblocked by closing the host sockets
