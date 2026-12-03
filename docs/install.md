# Install Fleetloom

Install the `fleetloom` CLI, bootstrap an inventory, then poll your SSH hosts. You do **not** need a repo checkout for day-to-day use.

Remote polls are **read-only** — see [safety.md](safety.md) for what Fleetloom runs over SSH.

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
go install github.com/Rouche01/fleetloom/cmd/fleetloom@v0.1.0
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
# writes ~/.config/fleetloom/servers.json — edit hosts, tags, SSH defaults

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

Inventory field guide: [inventory.md](inventory.md).

## MCP server (optional)

Works with Cursor, Claude Desktop, Claude Code, VS Code, Windsurf, and other MCP clients. Install the CLI (above), then for Cursor click:

[![Add to Cursor](https://cursor.com/deeplink/mcp-install-dark.svg)](cursor://anysphere.cursor-deeplink/mcp/install?name=fleetloom&config=eyJjb21tYW5kIjoibnB4IiwiYXJncyI6WyIteSIsIkBmbGVldGxvb20vbWNwQDAuMi40Il0sImVudiI6eyJGTEVFVExPT01fQklOIjoiZmxlZXRsb29tIiwiRkxFRVRMT09NX0lOVkVOVE9SWSI6In4vLmNvbmZpZy9mbGVldGxvb20vc2VydmVycy5qc29uIn19)

Configs for other clients + troubleshooting: [mcp.md](mcp.md).

## Develop from source

```bash
git clone https://github.com/Rouche01/fleetloom.git
cd fleetloom
go test ./...
go run ./cmd/fleetloom version
```
