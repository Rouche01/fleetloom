# Release checklist

Maintainer steps for cutting a **CLI** (`v*`) or **MCP** (`mcp-v*`) release. Do not rely on memory for version pins: npm publish does not update docs, deeplinks, or Cursor Directory by itself.

## Tracks

| Track | Tag | What it triggers |
| --- | --- | --- |
| CLI | `vX.Y.Z` (e.g. `v0.2.4`) | `.github/workflows/release.yml` → GoReleaser → GitHub Release (**Latest**, binaries) + Homebrew cask in `Rouche01/homebrew-fleetloom` |
| MCP | `mcp-vX.Y.Z` (e.g. `mcp-v0.3.0`) | `.github/workflows/publish-mcp.yml` → npm Trusted Publishing for `@fleetloom/mcp` **and** a GitHub Release (**not** Latest — both tracks show on the Releases page) |

Site deploys separately on pushes to `main` that touch `site/**`, `docs/**`, etc. Pin bumps that should hit the live site need to be on `main` before or with the tag.

---

## MCP (`@fleetloom/mcp`)

### 1. Bump the package

- [ ] Set `version` in [`adapters/mcp-ts/package.json`](../adapters/mcp-ts/package.json)
- [ ] Refresh lockfile if needed: `cd adapters/mcp-ts && npm install`
- [ ] If publishing to the official MCP Registry, keep `mcpName` in sync (when present) with `server.json`

### 2. Update every pin to the new version

Search for `@fleetloom/mcp@` and replace. Typical files:

- [ ] [`mcp.json`](../mcp.json)
- [ ] [`adapters/mcp-ts/mcp.example.json`](../adapters/mcp-ts/mcp.example.json)
- [ ] [`adapters/mcp-ts/README.md`](../adapters/mcp-ts/README.md)
- [ ] [`docs/mcp.md`](mcp.md) (snippets + local plugin notes)
- [ ] [`docs/install.md`](install.md) (if it pins MCP)
- [ ] [`README.md`](../README.md)
- [ ] [`site/public/index.html`](../site/public/index.html) — Cursor deeplink **and** web install fallback (`config=` base64 payloads must match the new version)

Quick check:

```bash
rg '@fleetloom/mcp@' --glob '!**/node_modules/**'
```

Expect only the new version (plus any intentional historical notes).

### 3. Ship

- [ ] Commit and push `main` (site deploy picks up docs/deeplink)
- [ ] Tag and push: `git tag mcp-vX.Y.Z && git push origin mcp-vX.Y.Z`
- [ ] Confirm Actions: `publish-mcp` succeeded (npm **and** GitHub Release `mcp-vX.Y.Z`, not Latest)
- [ ] Confirm npm: `npm view @fleetloom/mcp version`
- [ ] Confirm GitHub: Releases lists **MCP X.Y.Z**; Latest badge stays on the newest CLI `v*` release

### 4. After publish

- [ ] Re-import / update Cursor Directory listing if it cached `mcp.json`
- [ ] If listed on Glama: Sync + Build, then **manually** Create & Publish Release using the **npm** version (keep Glama auto-release **off** — see Glama section)
- [ ] Note the version in [Discussions](https://github.com/Rouche01/fleetloom/discussions/1) only if users need a migration hint

---

## CLI (`fleetloom`)

### 1. Ready the tree

- [ ] `main` is green; changelog-worthy changes are merged
- [ ] Version in tag matches what you intend users to see (`fleetloom version` comes from GoReleaser ldflags)
- [ ] Curated GitHub Release notes committed on `main` (required before tagging):

  | File | Required? | Purpose |
  | --- | --- | --- |
  | [`docs/releases/vX.Y.Z.md`](releases/) | **yes** | Release body (Highlights, upgrade notes, optional Commits). GoReleaser uses `--release-notes` and skips its auto changelog. |
  | [`docs/releases/vX.Y.Z.name`](releases/) | no | One-line GitHub release title (e.g. `v0.4.0 — Optional Beszel telemetry`). Defaults to the tag. |

  Shape the `.md` like [v0.3.0](https://github.com/Rouche01/fleetloom/releases/tag/v0.3.0) / [`v0.4.0.md`](releases/v0.4.0.md): start at `## Highlights` (no H1 — the `.name` file owns the title).

### 2. Ship

Preferred (checks clean `origin/main`, requires notes on `HEAD`, runs tests, tags, pushes):

```bash
scripts/release-cli.sh 0.4.0           # prompts + notes preview; use --dry-run first
scripts/release-cli.sh 0.4.0 --yes     # non-interactive
```

Manual equivalent:

- [ ] Confirm `docs/releases/vX.Y.Z.md` (and optional `.name`) are on `origin/main`
- [ ] Tag and push: `git tag -a vX.Y.Z -m "Release vX.Y.Z" && git push origin vX.Y.Z`
- [ ] Confirm Actions: `release` / GoReleaser succeeded (body = notes file, title = `.name` or tag)
- [ ] Confirm GitHub Release assets exist and this CLI release is marked **Latest**
- [ ] Confirm Homebrew: `brew update && brew upgrade --cask fleetloom` (or install) lands `X.Y.Z`

### 3. After publish

- [ ] Spot-check `fleetloom status --demo` and `fleetloom place --demo` on the new binary
- [ ] If MCP docs mention a minimum CLI version, update them
- [ ] Do **not** hand-edit the release body for routine releases — fix the notes file and only re-edit on GitHub for emergencies

CLI and MCP versions can diverge. That is fine; do not force them to match unless a feature requires it.

---

## Both / shared

- [ ] No secrets in the commit (`.env`, keys, private inventory)
- [ ] Safety docs still match what the probe script does if collection changed
- [ ] Landing / docs copy still true for new flags or tools

## Official MCP Registry (metadata; separate from `mcp-v*` tag mechanics)

The [MCP Registry](https://modelcontextprotocol.io/registry/quickstart) hosts **metadata only**. Order matters: `mcpName` must already be on the **published** npm tarball before `mcp-publisher publish`.

Artifacts live under [`adapters/mcp-ts/`](../adapters/mcp-ts/):

- [`package.json`](../adapters/mcp-ts/package.json) → `"mcpName": "io.github.Rouche01/fleetloom"`
- [`server.json`](../adapters/mcp-ts/server.json) → `"name"` must equal `mcpName`; `description` ≤ 100 chars; `packages[].version` matches npm

### First publish / version bump

- [ ] Bump MCP package version (and all `@fleetloom/mcp@` pins) per MCP checklist above
- [ ] Keep `mcpName` / `server.json` `name` identical (`io.github.Rouche01/fleetloom`)
- [ ] Set `server.json` `version` and `packages[0].version` to the new npm version
- [ ] Tag + push `mcp-vX.Y.Z` (or otherwise publish `@fleetloom/mcp` with `mcpName` in the tarball)
- [ ] Confirm npm: `npm view @fleetloom/mcp mcpName` prints `io.github.Rouche01/fleetloom`
- [ ] Install CLI: `brew install mcp-publisher` (or binary from registry releases)
- [ ] From `adapters/mcp-ts`: `mcp-publisher validate` then `mcp-publisher login github` then `mcp-publisher publish`
- [ ] Verify: `curl -s 'https://registry.modelcontextprotocol.io/v0.1/servers?search=fleetloom'`

Namespace note: GitHub login only allows `io.github.Rouche01/*`. Repo is personal (`Rouche01/fleetloom`), so that matches.

## Glama (directory listing; not a git tag)

Glama releases are **not** GitHub/`mcp-v*` tags. They are container builds on Glama used for safety checks and search ranking. They do not publish npm or Homebrew.

**Version rule:** Glama’s release semver must be the **`@fleetloom/mcp` npm version** (or greater if you already published a wrong higher number — Glama refuses downgrades). Never type a CLI `v*` tag into Create Release.

**Auto-release:** keep **off** on this monorepo. Auto-release keys off GitHub’s Latest release (the CLI), which is the wrong semver for the MCP listing. Both tracks still get GitHub Releases so they appear on the Releases page; Glama version is always typed manually as the **npm** version.

Admin: `https://glama.ai/mcp/servers/Rouche01/fleetloom/admin`

### First-time / after approval

- [ ] Root [`glama.json`](../glama.json) lists GitHub usernames under `maintainers`
- [ ] Claim via Admin → Score (org repos need `glama.json` + sync)
- [ ] Admin → Dockerfile: set build steps + CMD (preview on the right is read-only)
- [ ] Leave placeholder parameters empty unless startup needs secrets
- [ ] Clear optional diagnostic paths; leave pinned SHA empty to track `main` HEAD
- [ ] Turn **auto-release off**
- [ ] **Build** until status is `success`, then **Create & Publish Release** with the **npm** version

Suggested build steps (JSON array):

```json
[
  "curl -fsSL https://go.dev/dl/go1.27.4.linux-amd64.tar.gz -o /tmp/go.tgz && tar -C /usr/local -xzf /tmp/go.tgz && rm /tmp/go.tgz",
  "PATH=/usr/local/go/bin:$PATH CGO_ENABLED=0 go build -o /usr/local/bin/fleetloom ./cmd/fleetloom",
  "cd adapters/mcp-ts && npm ci && npm run build"
]
```

CMD arguments: `["node", "adapters/mcp-ts/dist/index.js"]`  
(Glama wraps with `mcp-proxy --`.)

Bump the Go tarball URL when [`go.mod`](../go.mod)’s `go` line moves.

### After each meaningful MCP change on `main` (or when you need a TDQS re-score)

- [ ] Admin → Dockerfile: **(sync)** if the head commit looks stale
- [ ] **Build**, then **Create & Publish Release** — version = current npm (must be **>** Glama’s latest if you cannot match exactly)
- [ ] Check Admin → Score / Discovery / **TDQS** after scans finish (tool description and `annotations` changes need a new Glama release to re-score)

### One-time repair (if Glama auto-shipped a CLI version / MCP tag has no Release)

```bash
# Ensure MCP appears on the Releases page without stealing Latest from the CLI
gh release create mcp-v0.3.1 --title "MCP 0.3.1" --latest=false --notes '@fleetloom/mcp@0.3.1'
# If the release already exists: gh release edit mcp-v0.3.1 --title "MCP 0.3.1" --latest=false
# Keep CLI as Latest (adjust tag if needed):
gh release edit v0.4.1 --latest
```

Then on Glama: Sync → Build → Create & Publish with a version **>** the bad auto release (e.g. `0.4.2` until you bump npm to align).

---

## Do not forget

1. **Pins ≠ npm.** Tagging `mcp-v*` publishes the package; leftover `@0.2.x` strings leave users on the old adapter.
2. **Deeplink base64.** Editing the visible `npx` text is not enough; regenerate both Cursor `cursor://…` and `cursor.com/en/install-mcp` `config=` values.
3. **Homebrew lag.** Cask updates follow the CLI release workflow; if `brew` shows an old version, check the `homebrew-fleetloom` tap commit and Actions, not only GitHub Releases.
4. **GitHub Latest = CLI.** MCP also gets a Release (title `MCP X.Y.Z`) but not the Latest badge. GitHub only allows one Latest.
5. **Glama auto-release off.** Manual Create & Publish with the npm version only.
