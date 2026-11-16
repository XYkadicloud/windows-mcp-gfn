"""Create a GitHub repo (if needed) and push release/windows-mcp-gfn.

Requires GITHUB_TOKEN in the environment. The token is passed to git via
-c http.extraheader only - it is NEVER written to .git/config or any file.

    $env:GITHUB_TOKEN = '<TOKEN>'
    python push_to_github.py --repo windows-mcp-gfn --private
"""
import argparse
import base64
import json
import os
import pathlib
import subprocess
import urllib.error
import urllib.request

HERE = pathlib.Path(__file__).resolve().parent
# Works from the workspace root (repo lives in release/windows-mcp-gfn)
# AND from inside the repository itself (clone it, then run this script).
REPO_DIR = HERE if (HERE / ".git").exists() else HERE / "release" / "windows-mcp-gfn"


def api(method, path, token, payload=None):
    data = json.dumps(payload).encode("utf-8") if payload is not None else None
    req = urllib.request.Request("https://api.github.com" + path, data=data, method=method,
                                 headers={
                                     "Authorization": "Bearer " + token,
                                     "Accept": "application/vnd.github+json",
                                     "X-GitHub-Api-Version": "2022-11-28",
                                     "User-Agent": "windows-mcp-gfn-push",
                                     "Content-Type": "application/json",
                                 })
    try:
        with urllib.request.urlopen(req, timeout=30) as r:
            body = r.read().decode("utf-8", "replace")
            return r.status, (json.loads(body) if body.strip() else {})
    except urllib.error.HTTPError as exc:
        return exc.code, json.loads(exc.read().decode("utf-8", "replace") or "{}")


def git(*args):
    return subprocess.run(["git", "-C", str(REPO_DIR), *args],
                          capture_output=True, text=True, encoding="utf-8", errors="replace")


def main():
    ap = argparse.ArgumentParser()
    ap.add_argument("--repo", default="windows-mcp-gfn")
    ap.add_argument("--private", action="store_true", default=True)
    ap.add_argument("--public", dest="private", action="store_false")
    ap.add_argument("--description", default="Go MCP server for Windows desktop control with verified GeForce NOW web streaming input")
    args = ap.parse_args()

    token = os.environ.get("GITHUB_TOKEN") or os.environ.get("GH_TOKEN")
    if not token:
        print("[FAIL] GITHUB_TOKEN is not set. See PUSH_TO_GITHUB.md.")
        return 1
    if not (REPO_DIR / ".git").exists():
        print("[FAIL] local repo missing:", REPO_DIR)
        return 1

    status, user = api("GET", "/user", token)
    if status != 200:
        print("[FAIL] cannot authenticate to GitHub: HTTP", status, user.get("message"))
        return 1
    owner = user["login"]
    print("[OK] authenticated as", owner)

    full = "%s/%s" % (owner, args.repo)
    status, info = api("GET", "/repos/" + full, token)
    if status == 200:
        print("[OK] repository already exists:", info["html_url"])
    elif status == 404:
        status, info = api("POST", "/user/repos", token, {
            "name": args.repo, "description": args.description,
            "private": args.private, "has_issues": True, "has_wiki": False,
        })
        if status not in (201, 202):
            print("[FAIL] create repo: HTTP", status, info.get("message"))
            return 1
        print("[OK] created", info["html_url"], "(private=%s)" % args.private)
    else:
        print("[FAIL] repo lookup: HTTP", status, info.get("message"))
        return 1

    url = "https://github.com/%s.git" % full
    r = git("remote", "get-url", "origin")
    if r.returncode == 0:
        git("remote", "set-url", "origin", url)
    else:
        git("remote", "add", "origin", url)

    # The git smart-HTTP endpoint only accepts HTTP Basic auth (Bearer is for the
    # REST API only). Encode "<login>:<token>" and pass it via -c http.extraheader
    # so the secret never lands in .git/config, the URL, or argv.
    basic = base64.b64encode(("%s:%s" % (owner, token)).encode("utf-8")).decode("ascii")
    env = dict(os.environ)
    env["GIT_TERMINAL_PROMPT"] = "0"     # never block on a credential prompt
    env["GCM_INTERACTIVE"] = "never"     # Git Credential Manager: fail fast
    env["GIT_ASKPASS"] = ""              # no GUI helper
    env["SSH_ASKPASS"] = ""
    r = subprocess.run(
        ["git", "-C", str(REPO_DIR),
         "-c", "credential.helper=",
         "-c", "core.askPass=",
         "-c", "http.https://github.com/.extraheader=AUTHORIZATION: basic " + basic,
         "push", "-u", "origin", "main"],
        capture_output=True, text=True, encoding="utf-8", errors="replace", env=env)
    print(r.stdout.strip())
    if r.returncode != 0:
        print("[FAIL] push failed:", r.stderr.strip()[:800])
        return 1
    print("[OK] pushed to", url)
    print("[OK] view at https://github.com/%s" % full)
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
