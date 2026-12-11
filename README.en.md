# Xinpianchang CLI (`xpc`)

[简体中文](README.md) | English

Official command-line client for [Xinpianchang](https://www.xinpianchang.com), built for both terminal users and AI coding assistants (Claude Code, Codex, etc.), bundled with an Agent Skill (`skills/xinpianchang`).

## Capabilities & Permission Boundaries

1. **Full management of your own assets**: works, private videos, notes, inspiration (muse), work albums, favorite folders, profile, privacy settings, awards, and brand collaborations.
2. **Strict read-only access for others' content**: query your favorites, likes, watch history, and following list. Liking, bookmarking, commenting, following, direct messaging, global search, and account registration are not supported.
3. **Server-enforced membership rules**: VIP/SVIP entitlements, storage quotas, and content moderation rules are enforced on the server and cannot be bypassed by the CLI.
4. **Downloads restricted to your own uploads**: download original or transcoded files of works you uploaded. For works by other creators, only the web URL is returned (`xpc download web-url <ID>`).
5. **Security guardrails**: web-based device code login with granular scopes; credentials stored in the OS keyring by default (macOS Keychain / Windows Credential Manager / Linux Secret Service); all write operations support `--dry-run` preview and require explicit `--yes` confirmation with idempotency protection.

## Installation

### Option 1: Let your AI assistant install it (Recommended)

Send the following prompt to Claude Code, Codex, or another AI assistant to handle installation, Skill setup, and authorization:

```text
Please set up the official Xinpianchang CLI (xpc) on this machine so you can help manage my Xinpianchang portfolio and inspiration library.

1. Read the canonical installation guide (in Chinese):
   https://raw.githubusercontent.com/xinpianchang/xpc-cli/main/INSTALL.md
2. Follow the guide to read the public distribution.json, download and verify the SHA-256 checksum of the latest release archive, and install both the xpc CLI and its bundled Skill to the appropriate agent skills directory. Do not pin a version unless I explicitly ask for one.
3. Run `xpc auth login --begin`, show me the authorization URL and user code, wait for me to verify the account and manually enter the code in my browser, then run `xpc auth login --complete`.
4. Verify the installation and login state (`xpc --version` / `xpc auth status`), then let me know what we can do next.
```

### Option 2: Download prebuilt release binaries

Download `xpc-cli-v<version>.zip` from [GitHub Releases](https://github.com/xinpianchang/xpc-cli/releases), extract it, and run the installer (no `sudo` required; installs both `xpc` and the Claude Code / Codex Skill):

- **macOS / Linux**:
  ```sh
  sh ./xpc-cli-v<version>/install.sh
  ```
- **Windows (PowerShell)**:
  ```powershell
  powershell -ExecutionPolicy Bypass -File .\xpc-cli-v<version>\install.ps1
  ```

### Option 3: Install via `go install`

Requires Go 1.25+:

```sh
go install github.com/xinpianchang/xpc-cli/cmd/xpc@latest
```

## Quick Start

### 1. Sign in

```sh
# Interactive terminal login (prints URL, user code, and QR code, then waits for browser confirmation)
xpc auth login

# Non-blocking two-step login (for AI Agents)
xpc auth login --begin
# After opening the URL in your browser and entering the user code:
xpc auth login --complete
```

Only read-only scopes are checked by default on the authorization page. Enable write, delete, or download scope groups as needed.

### 2. Common commands

Every command writes a unified JSON envelope to stdout: `{ "ok": true/false, "data": ..., "error": ..., "meta": ... }`.

```sh
xpc auth status                            # Inspect local login status and granted scopes
xpc profile get                            # View your profile
xpc works list --per-page 10               # List your works
xpc works get <work-id>                    # View editable details of a work
xpc notes list                             # List your notes
xpc favorites list                         # List your favorited works (read-only)
xpc download work <work-id> -o ./out.mp4   # Download a work you uploaded
xpc self update                            # Check for a newer CLI release
xpc auth logout                            # Sign out and revoke this device
```

Preview write operations with `--dry-run` before confirming with `--yes`:

```sh
xpc profile update --profile "Director / Editor" --dry-run
xpc profile update --profile "Director / Editor" --yes
```

Explore all commands and flags:

```sh
xpc --help
xpc <group> --help
```

## Repository Layout

- `cmd/xpc`: CLI entrypoint
- `internal/client`: HTTP client, OS keyring storage, and serialized token refresh
- `internal/commands`: command definitions, validation, upload/download, and update checks
- `skills/xinpianchang`: bundled AI Agent Skill
- `scripts/release`: cross-platform release build scripts, installers, and `INSTALL.md` template

## Local Development & Building

Requires Go 1.25+:

```sh
go vet ./...
go test -race ./...
go build -trimpath -o bin/xpc ./cmd/xpc
```

Build the cross-platform release bundle (macOS / Linux / Windows):

```sh
sh scripts/release/build.sh 0.3.0 xinpianchang/xpc-cli
```

Artifacts are written to `dist/release-v<version>/`, including `xpc-cli-v<version>.zip`, `checksums.txt`, `distribution.json`, and `INSTALL.md`.

## Security

See [SECURITY.md](SECURITY.md) for reporting security vulnerabilities.

## License

Licensed under the [MIT License](LICENSE).
