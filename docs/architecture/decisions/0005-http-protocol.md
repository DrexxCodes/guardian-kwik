# 0005 HTTP as first transport behind a protocol interface
Status: accepted. `/v1` JSON and streaming over HTTP, with `pkg/protocol.Client` so other transports can be added. Plain HTTP is acceptable on a trusted LAN in v0.1, TLS is configurable via `tls.verify` and reverse proxies.
