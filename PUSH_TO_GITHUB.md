# Publishing this repository to GitHub

## Current state (measured on the control machine, 2026-11-16)

| Check | Result |
|---|---|
| `git` | installed, `2.55.0.windows.3` |
| git identity | `XYKadi` / `180416938+XYkadicloud@users.noreply.github.com` |
| GitHub account (from gh config) | `XYkadicloud` |
| `gh` CLI | **not installed** (only stale config remains) |
| OAuth token in gh config | **none** |
| Windows Credential Manager `github.com` entry | **none** |
| SSH keys authenticating to `git@github.com` | **none** (4 keys tested, all `Permission denied`) |
| Network to `github.com` | OK (HTTP 200) |

**Conclusion:** there is no usable GitHub credential on this machine, so the
repository was assembled and committed **locally** but not pushed. Pushing is a
one-step operation once a token exists; do not commit a token to git.

The local repository is at `release/windows-mcp-gfn/` with branch `main` and an
initial commit. It contains no credentials (verified by an automated scan).

---

## Option A - Personal Access Token (recommended, fully scriptable)

1. Create a token at <https://github.com/settings/tokens>.
   - Fine-grained token: grant `Contents: Read/Write` and, if you want the
     script to create the repository, `Administration: Read/Write`.
   - Or a classic token with `repo` scope.
2. Set it **only as an environment variable** (do not write it to a file in
   this repository):

   ```powershell
   $env:GITHUB_TOKEN = '<PASTE_TOKEN_HERE>'
   ```

3. Run the helper. It is present both in the repository root and in the
   workspace root, and resolves the repo location automatically:

   ```powershell
   python push_to_github.py --repo windows-mcp-gfn --private
   ```

   The helper calls the GitHub API to create the repo (if absent), then pushes
   using `http.extraheader` so the token is **never written into `.git/config`**.
   Omit `--private` to create a public repository.

4. Verify at `https://github.com/<owner>/<repo>`.

> If the environment is public-facing, prefer `--private`. The documentation
> includes LAN IPs, Tailscale IPs, and a Windows username, which are harmless
> in a private repo but are environment details you may not want public.

## Option B - Create the repo in the browser, then push

1. On GitHub, create a new empty repository (do **not** add a README/license).
2. Let Git Credential Manager sign you in once:

   ```powershell
   git -C release/windows-mcp-gfn remote add origin https://github.com/<OWNER>/<REPO>.git
   git -C release/windows-mcp-gfn push -u origin main
   ```

   A browser/credential dialog appears; after that, future pushes are cached.

## Option C - No CLI at all

Create an empty repository on GitHub, then upload a ZIP of
`release/windows-mcp-gfn/` (excluding `.git`) through the web UI's "upload
files" flow. This loses commit history but requires no token handling.

---

## Pre-push checklist

- [ ] `deploy_token.txt` is absent from the repository
- [ ] `mcp_config.json` is absent (only `mcp_config.example.json` is present)
- [ ] No `*.png` / screenshot files
- [ ] No SSH private keys
- [ ] `.gitignore` contains the credential patterns
- [ ] `git -C release/windows-mcp-gfn status --short` is clean
- [ ] Repository visibility decided (private recommended)

## After pushing

Rotate the MCP Bearer token if this repository is ever made public, and keep
`deploy_token.txt` only on the control machine. The service itself is unaffected
by repository visibility.
