"""Parameterized MCP Streamable HTTP client for windows-mcp-gfn.

No hardcoded endpoints, usernames, or tokens. Python standard library only.

Resolution order:
  1. explicit constructor args
  2. MCP_HOST / MCP_PORT / MCP_TOKEN / MCP_TOKEN_FILE environment variables
  3. mcp_config.json next to this script (copy from mcp_config.example.json)
"""
import base64
import json
import os
import pathlib
import urllib.error
import urllib.request

HERE = pathlib.Path(__file__).resolve().parent


class MCPError(Exception):
    pass


def load_config():
    p = HERE / "mcp_config.json"
    if p.exists():
        return json.loads(p.read_text(encoding="utf-8"))
    return {}


def resolve_token(cfg, token=None):
    if token:
        return token
    if os.environ.get("MCP_TOKEN"):
        return os.environ["MCP_TOKEN"]
    tf = os.environ.get("MCP_TOKEN_FILE") or cfg.get("token_file")
    if tf:
        p = pathlib.Path(tf)
        if p.exists():
            return p.read_text(encoding="utf-8").strip()
    raise MCPError("no token: pass token=, set MCP_TOKEN / MCP_TOKEN_FILE, "
                   "or provide token_file in mcp_config.json")


def resolve_bases(cfg, host=None, port=None):
    if host:
        return ["http://%s:%d" % (host, port or 8090)]
    if os.environ.get("MCP_HOST"):
        return ["http://%s:%s" % (os.environ["MCP_HOST"],
                                 os.environ.get("MCP_PORT", "8090"))]
    p = port or int(cfg.get("port", 8090))
    hosts = [h for h in ([cfg.get("host")] + list(cfg.get("fallback_hosts", []))) if h]
    if not hosts:
        raise MCPError("no endpoint: pass host=, set MCP_HOST, or configure "
                       "host/fallback_hosts in mcp_config.json")
    return ["http://%s:%d" % (h, p) for h in hosts]


class MCP:
    def __init__(self, host=None, port=None, token=None, timeout=30, cfg=None):
        self.cfg = cfg if cfg is not None else load_config()
        self.token = resolve_token(self.cfg, token)
        self.timeout = timeout
        self._id = 0
        self.base = None
        last = None
        for b in resolve_bases(self.cfg, host, port):
            try:
                self.base = b
                self.health()
                break
            except Exception as exc:
                last = exc
                self.base = None
        if self.base is None:
            raise MCPError("no reachable MCP endpoint: %s" % last)

    def _headers(self):
        return {
            "Content-Type": "application/json",
            "Accept": "application/json, text/event-stream",
            "Authorization": "Bearer " + self.token,
            "MCP-Protocol-Version": "2025-06-18",
        }

    def _post(self, payload, expect=True):
        data = json.dumps(payload).encode("utf-8")
        req = urllib.request.Request(self.base + "/mcp", data=data,
                                     headers=self._headers(), method="POST")
        try:
            with urllib.request.urlopen(req, timeout=self.timeout) as r:
                body = r.read().decode("utf-8", "replace")
                ctype = r.headers.get("Content-Type", "")
        except urllib.error.HTTPError as exc:
            raise MCPError("HTTP %s: %s" % (exc.code, exc.read().decode("utf-8", "replace")[:400]))
        if not expect or not body.strip():
            return None
        if "text/event-stream" in ctype or body.lstrip().startswith("data:"):
            chunks = [ln[5:].strip() for ln in body.splitlines() if ln.startswith("data:")]
            body = "\n".join(chunks) if chunks else body
        return json.loads(body)

    def health(self):
        req = urllib.request.Request(self.base + "/health", headers=self._headers(), method="GET")
        with urllib.request.urlopen(req, timeout=self.timeout) as r:
            return json.loads(r.read().decode("utf-8", "replace"))

    def initialize(self):
        self._id += 1
        return self._post({"jsonrpc": "2.0", "id": self._id, "method": "initialize",
                           "params": {"protocolVersion": "2025-06-18", "capabilities": {},
                                      "clientInfo": {"name": "mcp-client", "version": "1.0"}}})

    def notify_initialized(self):
        try:
            self._post({"jsonrpc": "2.0", "method": "notifications/initialized"}, expect=False)
        except MCPError:
            pass  # 202 with empty body is expected

    def list_tools(self):
        self._id += 1
        res = self._post({"jsonrpc": "2.0", "id": self._id, "method": "tools/list"})
        return [t["name"] for t in res.get("result", {}).get("tools", [])]

    def call_tool(self, name, arguments=None):
        self._id += 1
        res = self._post({"jsonrpc": "2.0", "id": self._id, "method": "tools/call",
                          "params": {"name": name, "arguments": arguments or {}}})
        if "error" in res:
            raise MCPError("RPC error %s: %s" % (res["error"].get("code"),
                                                res["error"].get("message")))
        content = res.get("result", {}).get("content", [])
        texts, images = [], []
        for c in content:
            if c.get("type") == "text":
                texts.append(c.get("text", ""))
            elif c.get("type") == "image":
                images.append((c.get("mimeType", "image/png"),
                               base64.b64decode(c.get("data", ""))))
        return "\n".join(texts), images

    @staticmethod
    def save_image(item, path):
        mime, data = item
        pathlib.Path(path).write_bytes(data)
        return path


if __name__ == "__main__":
    m = MCP()
    print(json.dumps(m.health(), ensure_ascii=False, indent=2))
    print("tools:", len(m.list_tools()))
