# Security notes

## What is NOT in this repository

The following were deliberately excluded and are enforced by `.gitignore`:

- `deploy_token.txt` - the HTTP Bearer token
- `mcp_config.json` - local endpoint/token-file configuration
- `config.yaml`, `.env*`, `*.key`, `*.pem`, `*.ppk`, `id_ed25519*` - credentials
- `*.png` / `*.jpg` - screenshots (may contain account names, UIDs, session data)
- `server.log`, `__pycache__`, build scratch

If you fork this repository, **generate your own token** and keep it off git.

## Transport

- Binding `127.0.0.1` needs no token. Binding `0.0.0.0` or a Tailscale address
  **requires** `-token`; the program exits rather than starting unauthenticated.
- Token is read from `Authorization: Bearer`, `X-MCP-Token`, or `?token=`.
- Notifications return `202` with no body; tool calls are serialized by a mutex
  because desktop input state is stateful.
- Recommended: firewall allow-list limited to the LAN / Tailscale subnet, plus
  a per-deployment random token. Never expose 8090 to the public internet.

## Tool safety defaults

- `Powershell-Tool` (arbitrary command execution) is **not registered** unless
  the server is started with `-enable-shell`.
- `-no-input` disables all 13 input tools for read-only inspection.
- `-selfcheck` prints static information only - no input, no window, no socket.
- `Game-Action-Tool` calls `ReleaseAll()` automatically on any failure, so held
  scancodes do not remain logically pressed. Always call `Release-All-Tool` when
  finishing a session.

## Input honesty

Every keyboard/mouse event is user-mode `SendInput`; the tool responses report
`is_real_hid: false` and the injected flags. No attempt is made to hide this
fact, spoof trusted DOM events, or bypass anti-cheat. `Pointer-Mode-Tool` reports
`fallback=true` when touch injection is unavailable rather than fabricating
touch events. See [README.md](README.md#boundaries) for the full boundary list.

## Reporting

This is a personal automation tool, not a networked service product. If you
find a credential leak in a fork, rotate the token immediately and remove it
from git history (`git filter-repo` / BFG), not just from the working tree.
