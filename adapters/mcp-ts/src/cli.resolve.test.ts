import assert from "node:assert/strict";
import { mkdtempSync, writeFileSync, chmodSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { describe, it } from "node:test";
import { resolveFleetloomBin } from "./cli.js";

describe("resolveFleetloomBin", () => {
  it("falls back when absolute FLEETLOOM_BIN is missing", () => {
    const missing = join(tmpdir(), "fleetloom-missing-bin", "fleetloom");
    const prev = process.env.FLEETLOOM_BIN;
    process.env.FLEETLOOM_BIN = missing;
    try {
      const resolved = resolveFleetloomBin();
      assert.notEqual(resolved, missing);
      // Prefer a real brew/path hit when present; otherwise bare name is OK.
      assert.ok(resolved === "fleetloom" || resolved.includes("fleetloom"));
    } finally {
      if (prev === undefined) delete process.env.FLEETLOOM_BIN;
      else process.env.FLEETLOOM_BIN = prev;
    }
  });

  it("keeps an absolute path that exists and is executable", () => {
    const dir = mkdtempSync(join(tmpdir(), "fleetloom-bin-"));
    const bin = join(dir, "fleetloom");
    writeFileSync(bin, "#!/bin/sh\nexit 0\n");
    chmodSync(bin, 0o755);
    const prev = process.env.FLEETLOOM_BIN;
    process.env.FLEETLOOM_BIN = bin;
    try {
      assert.equal(resolveFleetloomBin(), bin);
    } finally {
      if (prev === undefined) delete process.env.FLEETLOOM_BIN;
      else process.env.FLEETLOOM_BIN = prev;
      rmSync(dir, { recursive: true, force: true });
    }
  });
});
