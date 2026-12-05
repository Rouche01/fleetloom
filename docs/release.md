# Release checklist

Maintainer steps for cutting a **CLI** (`v*`) or **MCP** (`mcp-v*`) release. Do not rely on memory for version pins: npm publish does not update docs, deeplinks, or Cursor Directory by itself.

## Tracks

| Track | Tag | What it triggers |
| --- | --- | --- |
| CLI | `vX.Y.Z` (e.g. `v0.2.4`) | `.github/workflows/release.yml` → GoReleaser → GitHub Release + Homebrew cask in `Rouche01/homebrew-fleetloom` |
| MCP | `mcp-vX.Y.Z` (e.g. `mcp-v0.2.6`) | `.github/workflows/publish-mcp.yml` → npm Trusted Publishing for `@fleetloom/mcp` |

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
- [ ] Confirm Actions: `publish-mcp` succeeded
- [ ] Confirm npm: `npm view @fleetloom/mcp version`

### 4. After publish

- [ ] Re-import / update Cursor Directory listing if it cached `mcp.json`
- [ ] If listed on Glama, sync/rebuild if their mirror lags
- [ ] Note the version in [Discussions](https://github.com/Rouche01/fleetloom/discussions/1) only if users need a migration hint

---

## CLI (`fleetloom`)

### 1. Ready the tree

- [ ] `main` is green; changelog-worthy changes are merged
- [ ] Version in tag matches what you intend users to see (`fleetloom version` comes from GoReleaser ldflags)

### 2. Ship

- [ ] Tag and push: `git tag vX.Y.Z && git push origin vX.Y.Z`
- [ ] Confirm Actions: `release` / GoReleaser succeeded
- [ ] Confirm GitHub Release assets exist
- [ ] Confirm Homebrew: `brew update && brew upgrade --cask fleetloom` (or install) lands `X.Y.Z`

### 3. After publish

- [ ] Spot-check `fleetloom status --demo` and `fleetloom place --demo` on the new binary
- [ ] If MCP docs mention a minimum CLI version, update them

CLI and MCP versions can diverge. That is fine; do not force them to match unless a feature requires it.

---

## Both / shared

- [ ] No secrets in the commit (`.env`, keys, private inventory)
- [ ] Safety docs still match what the probe script does if collection changed
- [ ] Landing / docs copy still true for new flags or tools

## Official MCP Registry (optional, separate from npm tag)

When cutting a registry publish (not the same as `mcp-v*`):

- [ ] `mcpName` in `package.json` matches `server.json` `name` (`io.github.Rouche01/...`)
- [ ] Package version already on npm
- [ ] `mcp-publisher login github` → `mcp-publisher validate` → `mcp-publisher publish`
- [ ] Verify: `curl -s 'https://registry.modelcontextprotocol.io/v0.1/servers?search=fleetloom'`

## Glama (optional)

- [ ] Root [`glama.json`](../glama.json) lists maintainers
- [ ] After approval email: configure Dockerfile / admin build so stdio `initialize` + `tools/list` pass (CLI binary + MCP adapter in the image)

---

## Do not forget

1. **Pins ≠ npm.** Tagging `mcp-v*` publishes the package; leftover `@0.2.x` strings leave users on the old adapter.
2. **Deeplink base64.** Editing the visible `npx` text is not enough; regenerate both Cursor `cursor://…` and `cursor.com/en/install-mcp` `config=` values.
3. **Homebrew lag.** Cask updates follow the CLI release workflow; if `brew` shows an old version, check the `homebrew-fleetloom` tap commit and Actions, not only GitHub Releases.
