import assert from "node:assert/strict";
import { chmodSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { describe, it } from "node:test";
import { LIST_HOST_UNITS_MIN_CLI, listHostUnits } from "./cli.js";

describe("listHostUnits", () => {
  it("invokes fleetloom discover units --json with scope and patterns", async () => {
    const dir = mkdtempSync(join(tmpdir(), "fleetloom-mcp-units-"));
    const bin = join(dir, "fleetloom");
    writeFileSync(
      bin,
      `#!/bin/sh
json=0
discover=0
units=0
scope=""
patterns=""
server=""
prev=""
for arg in "$@"; do
  case "$prev" in
    --scope) scope="$arg"; prev="" ;;
    --pattern) patterns="$patterns $arg"; prev="" ;;
    --server) server="$arg"; prev="" ;;
    *)
      case "$arg" in
        --json) json=1 ;;
        discover) discover=1 ;;
        units) units=1 ;;
        --scope|--pattern|--server) prev="$arg" ;;
      esac
      ;;
  esac
done
if [ "$json" = 1 ] && [ "$discover" = 1 ] && [ "$units" = 1 ] && [ "$scope" = "system" ] && [ "$server" = "home" ]; then
  case "$patterns" in
    *"relay-os"*"ssh"*|*"ssh"*"relay-os"*)
      printf '%s\n' '{"scope":"system","summary":"ok","hosts":[{"serverId":"home","reachable":true,"candidates":[{"unit":"ssh.service","description":"OpenSSH","suggested":false}]}]}'
      exit 0
      ;;
  esac
fi
echo "unexpected args: $*" >&2
exit 1
`,
    );
    chmodSync(bin, 0o755);

    const prev = process.env.FLEETLOOM_BIN;
    process.env.FLEETLOOM_BIN = bin;
    try {
      const payload = (await listHostUnits(
        { bin, inventory: join(dir, "servers.json") },
        {
          serverId: "home",
          scope: "system",
          patterns: ["relay-os", "ssh"],
        },
      )) as {
        scope?: string;
        hosts?: Array<{ serverId?: string; candidates?: Array<{ unit?: string }> }>;
      };
      assert.equal(payload.scope, "system");
      assert.equal(payload.hosts?.[0]?.serverId, "home");
      assert.equal(payload.hosts?.[0]?.candidates?.[0]?.unit, "ssh.service");
    } finally {
      if (prev === undefined) delete process.env.FLEETLOOM_BIN;
      else process.env.FLEETLOOM_BIN = prev;
      rmSync(dir, { recursive: true, force: true });
    }
  });

  it("reports a minimum-version error when --scope is unknown", async () => {
    const dir = mkdtempSync(join(tmpdir(), "fleetloom-mcp-units-old-"));
    const bin = join(dir, "fleetloom");
    writeFileSync(
      bin,
      `#!/bin/sh
echo 'Error: unknown flag: --scope' >&2
exit 1
`,
    );
    chmodSync(bin, 0o755);

    const prev = process.env.FLEETLOOM_BIN;
    process.env.FLEETLOOM_BIN = bin;
    try {
      await assert.rejects(
        listHostUnits(
          { bin, inventory: join(dir, "servers.json") },
          { scope: "system" },
        ),
        (err: unknown) =>
          err instanceof Error && err.message === LIST_HOST_UNITS_MIN_CLI,
      );
    } finally {
      if (prev === undefined) delete process.env.FLEETLOOM_BIN;
      else process.env.FLEETLOOM_BIN = prev;
      rmSync(dir, { recursive: true, force: true });
    }
  });
});
