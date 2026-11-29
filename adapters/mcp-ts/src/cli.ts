import { spawn } from "node:child_process";
import { mkdtemp, writeFile, rm } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";

export type FleetloomConfig = {
  bin: string;
  inventory: string;
};

export function loadConfig(): FleetloomConfig {
  return {
    bin: process.env.FLEETLOOM_BIN?.trim() || "fleetloom",
    inventory:
      process.env.FLEETLOOM_INVENTORY?.trim() ||
      join(process.cwd(), "servers.json"),
  };
}

export type WorkloadRequest = {
  name: string;
  tags?: string[];
  minMemoryFreeMb?: number;
  minDiskFreeGb?: number;
  maxLoadPerCore?: number;
  stateful?: boolean;
  notes?: string;
};

export async function runFleetloom(
  config: FleetloomConfig,
  args: string[],
): Promise<unknown> {
  const fullArgs = ["--inventory", config.inventory, "--json", ...args];
  const { stdout, stderr, code } = await spawnCapture(config.bin, fullArgs);
  if (code !== 0) {
    throw new Error(
      `fleetloom exited ${code}: ${stderr.trim() || stdout.trim() || "unknown error"}`,
    );
  }
  const text = stdout.trim();
  if (!text) {
    throw new Error("fleetloom returned empty stdout");
  }
  try {
    return JSON.parse(text) as unknown;
  } catch (err) {
    const detail = err instanceof Error ? err.message : String(err);
    throw new Error(`failed to parse fleetloom JSON: ${detail}\n${text}`);
  }
}

export async function placeService(
  config: FleetloomConfig,
  request: WorkloadRequest,
): Promise<unknown> {
  const dir = await mkdtemp(join(tmpdir(), "fleetloom-place-"));
  const requestPath = join(dir, "request.json");
  try {
    await writeFile(requestPath, JSON.stringify(request), "utf8");
    return await runFleetloom(config, [
      "place",
      "--request-file",
      requestPath,
    ]);
  } finally {
    await rm(dir, { recursive: true, force: true });
  }
}

function spawnCapture(
  command: string,
  args: string[],
): Promise<{ stdout: string; stderr: string; code: number | null }> {
  return new Promise((resolve, reject) => {
    const child = spawn(command, args, {
      stdio: ["ignore", "pipe", "pipe"],
      env: process.env,
    });
    let stdout = "";
    let stderr = "";
    child.stdout.setEncoding("utf8");
    child.stderr.setEncoding("utf8");
    child.stdout.on("data", (chunk: string) => {
      stdout += chunk;
    });
    child.stderr.on("data", (chunk: string) => {
      stderr += chunk;
    });
    child.on("error", (err) => {
      reject(
        new Error(
          `failed to start ${command}: ${err.message}. Set FLEETLOOM_BIN to the Go binary path.`,
        ),
      );
    });
    child.on("close", (code) => {
      resolve({ stdout, stderr, code });
    });
  });
}
