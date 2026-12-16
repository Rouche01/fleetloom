import assert from "node:assert/strict";
import { chmodSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { describe, it } from "node:test";
import {
  RUNTIME_MIN_CLI,
  assertRuntimeEchoed,
  placeService,
} from "./cli.js";

describe("assertRuntimeEchoed", () => {
  it("passes when the field was not sent", () => {
    assert.doesNotThrow(() => assertRuntimeEchoed({}, undefined));
    assert.doesNotThrow(() => assertRuntimeEchoed({}, "docker"));
  });

  it("passes when the CLI echoes the same runtime", () => {
    assert.doesNotThrow(() =>
      assertRuntimeEchoed({ runtime: "systemd" }, "systemd"),
    );
    assert.doesNotThrow(() =>
      assertRuntimeEchoed({ runtime: "docker" }, "docker"),
    );
  });

  it("fails when the field was sent but not echoed", () => {
    assert.throws(
      () => assertRuntimeEchoed({ runtime: "systemd" }, undefined),
      (err: unknown) =>
        err instanceof Error && err.message === RUNTIME_MIN_CLI,
    );
    assert.throws(
      () => assertRuntimeEchoed({ runtime: "systemd" }, "docker"),
      (err: unknown) =>
        err instanceof Error && err.message === RUNTIME_MIN_CLI,
    );
  });
});

describe("placeService runtime echo", () => {
  it("errors when an old CLI drops runtime from the request echo", async () => {
    const dir = mkdtempSync(join(tmpdir(), "fleetloom-mcp-runtime-"));
    const bin = join(dir, "fleetloom");
    writeFileSync(
      bin,
      `#!/bin/sh
printf '%s\\n' '{"summary":"ok","request":{"name":"worker"},"candidates":[],"needsNewServer":false}'
exit 0
`,
    );
    chmodSync(bin, 0o755);

    const prev = process.env.FLEETLOOM_BIN;
    process.env.FLEETLOOM_BIN = bin;
    try {
      await assert.rejects(
        placeService(
          { bin, inventory: join(dir, "servers.json") },
          { name: "worker", runtime: "systemd" },
        ),
        (err: unknown) =>
          err instanceof Error && err.message === RUNTIME_MIN_CLI,
      );
    } finally {
      if (prev === undefined) delete process.env.FLEETLOOM_BIN;
      else process.env.FLEETLOOM_BIN = prev;
      rmSync(dir, { recursive: true, force: true });
    }
  });

  it("accepts a CLI that echoes runtime", async () => {
    const dir = mkdtempSync(join(tmpdir(), "fleetloom-mcp-runtime-ok-"));
    const bin = join(dir, "fleetloom");
    writeFileSync(
      bin,
      `#!/bin/sh
printf '%s\\n' '{"summary":"ok","request":{"name":"worker","runtime":"systemd"},"candidates":[],"needsNewServer":false}'
exit 0
`,
    );
    chmodSync(bin, 0o755);

    const prev = process.env.FLEETLOOM_BIN;
    process.env.FLEETLOOM_BIN = bin;
    try {
      const payload = (await placeService(
        { bin, inventory: join(dir, "servers.json") },
        { name: "worker", runtime: "systemd" },
      )) as { request?: { runtime?: string } };
      assert.equal(payload.request?.runtime, "systemd");
    } finally {
      if (prev === undefined) delete process.env.FLEETLOOM_BIN;
      else process.env.FLEETLOOM_BIN = prev;
      rmSync(dir, { recursive: true, force: true });
    }
  });
});
