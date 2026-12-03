# Fleetloom demo shot list (TokenLedger)

## Before you hit record

1. Use the **Fleetloom Demo** iTerm profile (font 18), or any large-font window.
2. Point Fleetloom at the **tagged** inventory so `internal-only` works:

```bash
export FLEETLOOM_INVENTORY=/Users/richardemate/Projects/fleetloom/servers.json
# or:
fleetloom status -i /Users/richardemate/Projects/fleetloom/servers.json
```

Your `~/.config/fleetloom/servers.json` currently has **no tags**, so `--required-tag internal-only` rejects every host there.

3. Warm-up (off camera):

```bash
fleetloom status -i /Users/richardemate/Projects/fleetloom/servers.json --no-cache
fleetloom place -i /Users/richardemate/Projects/fleetloom/servers.json \
  --name tokenledger --required-tag internal-only --tag internal-only \
  --min-ram-mb 1024 --min-disk-gb 5 --stateful \
  --notes "Node + SQLite AI spend tracker; encrypted keys; internal only" \
  --advise --explain --no-cache
```

Expected punchline: **Home ThinkPad (`home-thinkpad`)**.

4. Cursor: open the **tokenledger** repo, fresh chat, Fleetloom MCP enabled (inventory = tagged `servers.json`). Warm up off camera with the short prompt so the model infers from the repo → `place_service`.

## Shot A — Terminal (~8s)

```bash
fleetloom status -i /Users/richardemate/Projects/fleetloom/servers.json
```

Hold on the two-host summary. Cut.

## Shot B — Cursor (~30s)

In the tokenledger workspace, paste `cursor-prompt.txt` (`Where should I deploy this project on my fleet?`), send.
Expect the model to infer TokenLedger requirements from the repo, call `place_service` / `advise_deploy`, and recommend **Home ThinkPad**. Freeze on that. Do not hand the model RAM/tags in the prompt.

## Edit

- Full MP4 = A + B (~40s)
- Hero GIF = last ~10s of B (tool → recommendation)
- Gallery stills (already rendered here):
  - `01-status.png`
  - `02-place-advise.png`
  - `03-punchline.png`

## After recording

Drop your MP4/GIF next to these files as `demo.mp4` / `hero.gif` when ready; wire into README/site in the launch plan `demo-visuals` todo.
