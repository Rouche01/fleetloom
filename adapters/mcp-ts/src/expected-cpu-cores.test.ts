import assert from "node:assert/strict";
import { chmodSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { describe, it } from "node:test";
import {
  EXPECTED_CPU_CORES_MIN_CLI,
  assertExpectedCpuCoresEchoed,
  placeService,
  placeWorkloads,
} from "./cli.js";

describe("assertExpectedCpuCoresEchoed", () => {
  it("passes when the field was not sent", () => {
    assert.doesNotThrow(() => assertExpectedCpuCoresEchoed({}, undefined));
    assert.doesNotThrow(() =>
      assertExpectedCpuCoresEchoed({ expectedCpuCores: 0 }, undefined),
    );
  });

  it("passes when the CLI echoes a positive value", () => {
    assert.doesNotThrow(() =>
      assertExpectedCpuCoresEchoed({ expectedCpuCores: 2 }, 2),
    );
  });

  it("fails when the field was sent but not echoed", () => {
    assert.throws(
      () => assertExpectedCpuCoresEchoed({ expectedCpuCores: 1.5 }, undefined),
      (err: unknown) =>
        err instanceof Error && err.message === EXPECTED_CPU_CORES_MIN_CLI,
    );
    assert.throws(
      () => assertExpectedCpuCoresEchoed({ expectedCpuCores: 2 }, 0),
      (err: unknown) =>
        err instanceof Error && err.message === EXPECTED_CPU_CORES_MIN_CLI,
    );
  });
});

describe("placeService expectedCpuCores echo", () => {
  it("errors when an old CLI drops expectedCpuCores from the request echo", async () => {
    const dir = mkdtempSync(join(tmpdir(), "fleetloom-mcp-expected-cpu-"));
    const bin = join(dir, "fleetloom");
    writeFileSync(
      bin,
      `#!/bin/sh
# Old CLI: accept --request-file but omit expectedCpuCores from JSON echo.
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
          { name: "worker", expectedCpuCores: 2 },
        ),
        (err: unknown) =>
          err instanceof Error && err.message === EXPECTED_CPU_CORES_MIN_CLI,
      );
    } finally {
      if (prev === undefined) delete process.env.FLEETLOOM_BIN;
      else process.env.FLEETLOOM_BIN = prev;
      rmSync(dir, { recursive: true, force: true });
    }
  });

  it("accepts a CLI that echoes expectedCpuCores", async () => {
    const dir = mkdtempSync(join(tmpdir(), "fleetloom-mcp-expected-cpu-ok-"));
    const bin = join(dir, "fleetloom");
    writeFileSync(
      bin,
      `#!/bin/sh
printf '%s\\n' '{"summary":"ok","request":{"name":"worker","expectedCpuCores":2},"candidates":[],"needsNewServer":false}'
exit 0
`,
    );
    chmodSync(bin, 0o755);

    const prev = process.env.FLEETLOOM_BIN;
    process.env.FLEETLOOM_BIN = bin;
    try {
      const payload = (await placeService(
        { bin, inventory: join(dir, "servers.json") },
        { name: "worker", expectedCpuCores: 2 },
      )) as { request?: { expectedCpuCores?: number } };
      assert.equal(payload.request?.expectedCpuCores, 2);
    } finally {
      if (prev === undefined) delete process.env.FLEETLOOM_BIN;
      else process.env.FLEETLOOM_BIN = prev;
      rmSync(dir, { recursive: true, force: true });
    }
  });
});

describe("placeWorkloads expectedCpuCores echo", () => {
  it("errors when a step drops expectedCpuCores", async () => {
    const dir = mkdtempSync(join(tmpdir(), "fleetloom-mcp-plan-cpu-"));
    const bin = join(dir, "fleetloom");
    writeFileSync(
      bin,
      `#!/bin/sh
printf '%s\\n' '{"summary":"plan","steps":[{"summary":"a","request":{"name":"a","expectedCpuCores":2},"candidates":[],"needsNewServer":false},{"summary":"b","request":{"name":"b"},"candidates":[],"needsNewServer":false}],"needsNewServer":false}'
exit 0
`,
    );
    chmodSync(bin, 0o755);

    const prev = process.env.FLEETLOOM_BIN;
    process.env.FLEETLOOM_BIN = bin;
    try {
      await assert.rejects(
        placeWorkloads(
          { bin, inventory: join(dir, "servers.json") },
          [
            { name: "a", expectedCpuCores: 2 },
            { name: "b", expectedCpuCores: 1 },
          ],
        ),
        (err: unknown) =>
          err instanceof Error && err.message === EXPECTED_CPU_CORES_MIN_CLI,
      );
    } finally {
      if (prev === undefined) delete process.env.FLEETLOOM_BIN;
      else process.env.FLEETLOOM_BIN = prev;
      rmSync(dir, { recursive: true, force: true });
    }
  });
});
