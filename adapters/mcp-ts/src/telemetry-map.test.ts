import assert from "node:assert/strict";
import { chmodSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { describe, it } from "node:test";
import { TELEMETRY_MAP_MIN_CLI, telemetryMap } from "./cli.js";

describe("telemetryMap", () => {
  it("invokes fleetloom telemetry map --json via the configured bin", async () => {
    const dir = mkdtempSync(join(tmpdir(), "fleetloom-mcp-telemetry-"));
    const bin = join(dir, "fleetloom");
    writeFileSync(
      bin,
      `#!/bin/sh
# Expect: [--inventory PATH] --json telemetry map
json=0
telemetry=0
map=0
for arg in "$@"; do
  case "$arg" in
    --json) json=1 ;;
    telemetry) telemetry=1 ;;
    map) map=1 ;;
  esac
done
if [ "$json" = 1 ] && [ "$telemetry" = 1 ] && [ "$map" = 1 ]; then
  printf '%s\n' '{"configured":false,"systems":[],"hosts":[{"serverId":"home","state":"hub_unavailable","match":"none","reason":"off"}]}'
  exit 0
fi
echo "unexpected args: $*" >&2
exit 1
`,
    );
    chmodSync(bin, 0o755);

    const prev = process.env.FLEETLOOM_BIN;
    process.env.FLEETLOOM_BIN = bin;
    try {
      // runFleetloom re-resolves via FLEETLOOM_BIN on each call (ignores frozen config.bin).
      const payload = (await telemetryMap({
        bin,
        inventory: join(dir, "servers.json"),
      })) as {
        configured?: boolean;
        hosts?: Array<{ serverId?: string; state?: string }>;
      };
      assert.equal(payload.configured, false);
      assert.equal(payload.hosts?.[0]?.serverId, "home");
      assert.equal(payload.hosts?.[0]?.state, "hub_unavailable");
    } finally {
      if (prev === undefined) delete process.env.FLEETLOOM_BIN;
      else process.env.FLEETLOOM_BIN = prev;
      rmSync(dir, { recursive: true, force: true });
    }
  });

  it("reports a minimum-version error when the CLI predates telemetry map", async () => {
    const dir = mkdtempSync(join(tmpdir(), "fleetloom-mcp-telemetry-old-"));
    const bin = join(dir, "fleetloom");
    writeFileSync(
      bin,
      `#!/bin/sh
cat <<'EOF'
Connect Fleetloom to an optional metrics Hub.

Usage:
  fleetloom telemetry [command]
EOF
exit 0
`,
    );
    chmodSync(bin, 0o755);

    const prev = process.env.FLEETLOOM_BIN;
    process.env.FLEETLOOM_BIN = bin;
    try {
      await assert.rejects(
        telemetryMap({ bin, inventory: join(dir, "servers.json") }),
        (err: unknown) => err instanceof Error && err.message === TELEMETRY_MAP_MIN_CLI,
      );
    } finally {
      if (prev === undefined) delete process.env.FLEETLOOM_BIN;
      else process.env.FLEETLOOM_BIN = prev;
      rmSync(dir, { recursive: true, force: true });
    }
  });
});
