"""One-click launcher: check the MCP service, then open the GFN web client.

Config resolution is identical to mcp_client.py (mcp_config.json next to this
file, or MCP_HOST / MCP_TOKEN* environment variables). No secrets are stored
here. Exits 0 when healthy, 1 otherwise.

Pass --no-browser to run only the health check, without opening a browser.
"""
import json
import os
import pathlib
import sys
import urllib.request

HERE = pathlib.Path(__file__).resolve().parent


def load_config():
    p = HERE / "mcp_config.json"
    if p.exists():
        return json.loads(p.read_text(encoding="utf-8"))
    return {}


def main():
    cfg = load_config()
    token = os.environ.get("MCP_TOKEN")
    if not token:
        tf = os.environ.get("MCP_TOKEN_FILE") or cfg.get("token_file")
        if tf and pathlib.Path(tf).exists():
            token = pathlib.Path(tf).read_text(encoding="utf-8").strip()
    if not token:
        print("[FAIL] No token. Set MCP_TOKEN / MCP_TOKEN_FILE, or token_file in mcp_config.json.")
        return 1

    hosts = [h for h in ([os.environ.get("MCP_HOST") or cfg.get("host")]
                         + list(cfg.get("fallback_hosts", []))) if h]
    port = int(os.environ.get("MCP_PORT") or cfg.get("port", 8090))
    if not hosts:
        print("[FAIL] No endpoint configured.")
        return 1

    base, health = None, None
    last = None
    for h in hosts:
        candidate = "http://%s:%d" % (h, port)
        try:
            req = urllib.request.Request(
                candidate + "/health",
                headers={"Authorization": "Bearer " + token,
                         "MCP-Protocol-Version": "2025-06-18"}, method="GET")
            with urllib.request.urlopen(req, timeout=8) as r:
                health = json.loads(r.read().decode("utf-8", "replace"))
            base = candidate
            break
        except Exception as exc:
            last = exc
    if health is None:
        print("[FAIL] Service unreachable at %s" % ", ".join(hosts))
        print("       %s" % last)
        print("       The service auto-starts on the target machine at user logon")
        print("       (scheduled task 'WindowsMCP-GFN'). Check /health and firewall rules.")
        return 1

    print("=" * 62)
    print("  Windows MCP GFN - service is ONLINE")
    print("=" * 62)
    print("  endpoint : %s/mcp" % base)
    print("  version  : %s" % health.get("version"))
    print("  tools    : %s" % health.get("tools"))
    print("  transport: %s" % health.get("transport"))
    print("  protocol : %s" % health.get("protocolVersion"))
    print("-" * 62)
    print("  The service runs on the TARGET machine and auto-starts at logon.")
    print("  Nothing needs to be started on this machine.")
    print("-" * 62)

    guide = cfg.get("guide")
    if guide:
        print("  guide    : %s" % guide)
    print("=" * 62)

    no_browser = "--no-browser" in sys.argv
    if cfg.get("open_gfn_on_launch", True) and cfg.get("gfn_url") and not no_browser:
        import webbrowser
        url = cfg["gfn_url"]
        print("  Opening %s ..." % url)
        try:
            webbrowser.open(url)
        except Exception as exc:
            print("  [WARN] browser open failed: %s" % exc)
    return 0


if __name__ == "__main__":
    sys.exit(main())
