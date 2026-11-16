# Control-side tooling

These scripts run on the **control machine**, not on the Windows box being
controlled. They only talk to the MCP HTTP endpoint.

| File | Purpose |
|---|---|
| `mcp_client.py` | Parameterized MCP Streamable HTTP client (Python stdlib only) |
| `mcp_config.example.json` | Config template - copy to `mcp_config.json` (git-ignored) |
| `launch_mcp.py` | One-click health check + optional GFN browser launch |

## Configuration

Resolution order (first hit wins):

1. Explicit constructor arguments
2. Environment variables: `MCP_HOST`, `MCP_PORT`, `MCP_TOKEN`, `MCP_TOKEN_FILE`
3. `mcp_config.json` next to the script

```json
{
  "host": "192.168.1.100",
  "port": 8090,
  "fallback_hosts": ["100.64.0.1"],
  "token_file": "C:/path/to/deploy_token.txt",
  "gfn_url": "https://play.geforcenow.com/",
  "open_gfn_on_launch": true,
  "guide": "C:/path/to/AI_MCP_GFN_GUIDE.md"
}
```

`token_file` points to a plain text file containing only the Bearer token. The
token itself is never stored in this config, and neither file is committed.

## Usage

```python
from mcp_client import MCP

m = MCP()                     # auto-resolves config, probes candidates
print(m.health())             # {'ok': True, 'version': '0.5.0-gfn', 'tools': 22, ...}
print(m.initialize())
m.notify_initialized()
print(m.list_tools())

text, images = m.call_tool("Screenshot-Tool")
m.save_image(images[0], "shot.png")

text, images = m.call_tool("Capture-Frames-Tool", {"count": 4, "cols": 2})
print(text)                   # JSON meta: full_time / timestamp / offset_ms
```

`call_tool()` returns `(text, images)` where `images` is a list of
`(mime_type, bytes)` tuples; PNG blocks are base64-decoded automatically.

```powershell
python tools\launch_mcp.py                # health check + open GFN in browser
python tools\launch_mcp.py --no-browser   # health check only, no window opened
```
