# MAXS (Maximum Speed)

Lightweight sibling of [maxss](../maxss). Same idea (TLS 1.3 + WebSocket, configurable SNI, TCP & UDP relay) but with a simpler crypto stack tuned for **speed** instead of maximum stealth.

For the full / heavy version see maxss.

## Install CLI Version

```bash
git clone https://github.com/soslaxx/maxs
cd maxs
chmod +x install.sh
sudo ./install.sh
```

## First Run

```bash
maxs
```

In the menu:
- choose `9` (`Quick fast config`) to create a working config quickly;
- then create a user and generate a subscription link.

## What is different from maxss

- Single AEAD layer (ChaCha20-Poly1305) instead of the layered AES-GCM + XChaCha + HMAC + mask stack.
- HKDF-SHA256 instead of HKDF-SHA512.
- No frame padding, no jitter, no rekey scheduler.
- Smaller frame header (8 bytes), fewer allocations.
- Same TLS 1.3 over WebSocket carrier with configurable SNI, so it still looks like normal HTTPS to passive DPI.
- Supports TCP and UDP relay through a SOCKS5 client (same as maxss).
