# Install Fleetloom

Install the `fleetloom` CLI, bootstrap an inventory, then poll your SSH hosts. You do **not** need a repo checkout for day-to-day use. New here? Start with [how it works](how-it-works.md).

Remote polls are **read-only** — see [safety](safety.md) for what Fleetloom runs over SSH.

## Requirements

- A machine with the OpenSSH `ssh` client (macOS and Linux have it)
- Hosts you can already reach with `ssh <host>` (Tailscale optional)
- Docker on the hosts is optional; it adds per-container detail

No agent or daemon is installed on your servers.

## Homebrew (recommended)

macOS or Linux with [Homebrew](https://brew.sh):

```bash
brew install --cask Rouche01/fleetloom/fleetloom
fleetloom version
```

Upgrade later with:

```bash
brew upgrade --cask fleetloom
```

Binary path (for MCP or scripts): `$(brew --prefix)/bin/fleetloom`.

## GitHub Release binary

1. Open [Releases](https://github.com/Rouche01/fleetloom/releases)
2. Download the archive for your OS/arch (`darwin` / `linux` × `amd64` / `arm64`) — prefer `.tar.gz`
3. Unpack and put `fleetloom` on your `PATH` (for example `/usr/local/bin`)

```bash
# example (Apple Silicon)
tar -xzf fleetloom_*_darwin_arm64.tar.gz
sudo mv fleetloom /usr/local/bin/
fleetloom version
```

Checksums ship as `fleetloom_*_checksums.txt` on the same release.

## `go install`

Requires Go on your machine:

```bash
go install github.com/Rouche01/fleetloom/cmd/fleetloom@latest
```

Ensure `$(go env GOPATH)/bin` (or `$GOBIN`) is on your `PATH`.

## First run

Try without a fleet (bundled sample inventory + fixtures, no SSH):

```bash
fleetloom status --demo
fleetloom place --demo
fleetloom headroom --demo
```

Then wire your own hosts:

```bash
fleetloom init
# writes ~/.config/fleetloom/servers.json
# edit hosts, tags, SSH defaults

fleetloom doctor
# checks SSH reachability, tools, Docker access

fleetloom status
# or: fleetloom status -i ~/.config/fleetloom/servers.json
```

Optional Tailscale draft inventory (review before adopting):

```bash
fleetloom discover
fleetloom discover --write discovered.servers.json
```

Placement example:

```bash
fleetloom place \
  --name batch-worker \
  --tag cpu-heavy --tag internal-only \
  --min-ram-mb 2048 --min-disk-gb 20
```

Next: [how it works](how-it-works.md) for the full tour, and the [inventory](inventory.md) field guide.

## Upgrade and uninstall

```bash
brew upgrade --cask fleetloom        # upgrade
brew uninstall --cask fleetloom      # remove the binary
```

Fleetloom keeps only local files: your inventory in `~/.config/fleetloom/` and a short-lived snapshot cache in `~/.cache/fleetloom/`. Delete them to clean up completely. Nothing is left on your servers.

## MCP server (optional)

Works with Cursor, Claude Desktop, Claude Code, VS Code, Windsurf, and other MCP clients. Install the CLI (above), then for Cursor click:

[![Add to Cursor](https://cursor.com/deeplink/mcp-install-dark.svg)](cursor://anysphere.cursor-deeplink/mcp/install?name=fleetloom&config=eyJjb21tYW5kIjoibnB4IiwiYXJncyI6WyIteSIsIkBmbGVldGxvb20vbWNwQDAuMTAuMCJdLCJlbnYiOnsiRkxFRVRMT09NX0JJTiI6ImZsZWV0bG9vbSIsIkZMRUVUTE9PTV9JTlZFTlRPUlkiOiJ+Ly5jb25maWcvZmxlZXRsb29tL3NlcnZlcnMuanNvbiJ9fQ==)

Configs for other clients + troubleshooting: [MCP](mcp.md).

## Develop from source

```bash
git clone https://github.com/Rouche01/fleetloom.git
cd fleetloom
go test ./...
go run ./cmd/fleetloom version
```
