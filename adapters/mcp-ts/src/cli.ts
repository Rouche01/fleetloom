import { spawn, spawnSync } from "node:child_process";
import { accessSync, constants } from "node:fs";
import { mkdtemp, writeFile, rm } from "node:fs/promises";
import { homedir, tmpdir } from "node:os";
import { delimiter, isAbsolute, join } from "node:path";

export type FleetloomConfig = {
  bin: string;
  /** When unset, the Go CLI resolves ~/.config/fleetloom/servers.json itself. */
  inventory?: string;
};

/** Expand a leading ~/ to the user home directory (for MCP env / deeplinks). */
export function expandUserPath(p: string): string {
  if (p === "~") return homedir();
  if (p.startsWith("~/") || p.startsWith("~\\")) {
    return join(homedir(), p.slice(2));
  }
  return p;
}

/** Directories Cursor/GUI apps often omit from PATH (Homebrew, local installs). */
const EXTRA_BIN_DIRS = [
  "/opt/homebrew/bin",
  "/usr/local/bin",
  join(homedir(), ".local", "bin"),
];

function isExecutable(path: string): boolean {
  try {
    accessSync(path, constants.X_OK);
    return true;
  } catch {
    return false;
  }
}

function pathWithExtras(base = process.env.PATH ?? ""): string {
  const parts = base.split(delimiter).filter(Boolean);
  for (const dir of EXTRA_BIN_DIRS) {
    if (!parts.includes(dir)) parts.unshift(dir);
  }
  return parts.join(delimiter);
}

/**
 * Resolve the fleetloom binary for Cursor MCP, where PATH is often minimal
 * and bare `fleetloom` fails even when Homebrew installed it.
 *
 * Stale absolute `FLEETLOOM_BIN` values (e.g. a removed local `go build -o bin/…`)
 * fall through to PATH / Homebrew probes instead of failing with ENOENT.
 */
export function resolveFleetloomBin(raw?: string): string {
  const requested = expandUserPath((raw ?? process.env.FLEETLOOM_BIN)?.trim() || "fleetloom");

  if (isAbsolute(requested) && isExecutable(requested)) {
    return requested;
  }

  // Absolute-but-missing: search for a working `fleetloom`, not the dead path.
  const name = isAbsolute(requested) ? "fleetloom" : requested;

  const enrichedPath = pathWithExtras();
  const which = spawnSync("which", [name], {
    encoding: "utf8",
    env: { ...process.env, PATH: enrichedPath },
  });
  const fromWhich = which.stdout?.trim();
  if (which.status === 0 && fromWhich && isExecutable(fromWhich)) {
    return fromWhich;
  }

  for (const dir of EXTRA_BIN_DIRS) {
    const candidate = join(dir, name);
    if (isExecutable(candidate)) {
      return candidate;
    }
  }

  // Prefer returning the last known absolute request so spawn errors show it,
  // otherwise the bare command name.
  return isAbsolute(requested) ? requested : name;
}

export function loadConfig(): FleetloomConfig {
  const inventoryEnv = process.env.FLEETLOOM_INVENTORY?.trim();
  return {
    // Resolve on each read so a fixed brew install (or removed stale path)
    // is picked up without restarting the MCP process.
    get bin() {
      return resolveFleetloomBin();
    },
    inventory: inventoryEnv ? expandUserPath(inventoryEnv) : undefined,
  };
}

export type WorkloadRequest = {
  name?: string;
  /** docker (default) | systemd (opt-in). */
  runtime?: "docker" | "systemd";
  tags?: string[];
  requiredTags?: string[];
  forbiddenTags?: string[];
  antiAffinityServices?: string[];
  minMemoryFreeMb?: number;
  minDiskFreeGb?: number;
  maxLoadPerCore?: number;
  minCpuCores?: number;
  /** Steady-state cores to keep busy; projects post-placement load. */
  expectedCpuCores?: number;
  requiredPorts?: number[];
  needsGpu?: boolean;
  minVramMb?: number;
  stateful?: boolean;
  notes?: string;
  preset?: string;
};

export type PlaceOptions = {
  composePath?: string;
  preset?: string;
  explain?: boolean;
  advise?: boolean;
  host?: string;
  teach?: boolean;
};

export async function runFleetloom(
  config: FleetloomConfig,
  args: string[],
): Promise<unknown> {
  const fullArgs = ["--json", ...args];
  if (config.inventory) {
    fullArgs.unshift("--inventory", config.inventory);
  }
  // Always re-resolve: `{...config}` spreads freeze bin, and stale absolute
  // FLEETLOOM_BIN should fall back to Homebrew on each tool call.
  const bin = resolveFleetloomBin();
  const { stdout, stderr, code } = await spawnCapture(bin, fullArgs);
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
  options: PlaceOptions = {},
): Promise<unknown> {
  const dir = await mkdtemp(join(tmpdir(), "fleetloom-place-"));
  const requestPath = join(dir, "request.json");
  try {
    await writeFile(requestPath, JSON.stringify(request), "utf8");
    const args = ["place", "--request-file", requestPath];
    if (options.composePath?.trim()) {
      args.push("--from-compose", expandUserPath(options.composePath.trim()));
    }
    if (options.preset?.trim()) {
      args.push("--preset", options.preset.trim());
    } else if (request.preset?.trim()) {
      args.push("--preset", request.preset.trim());
    }
    if (options.explain) {
      args.push("--explain");
    }
    if (options.advise) {
      args.push("--advise");
    }
    if (options.host?.trim()) {
      args.push("--host", options.host.trim());
    }
    if (options.teach) {
      args.push("--teach");
    }
    const payload = await runFleetloom(config, args);
    assertExpectedCpuCoresEchoed(
      request,
      echoedExpectedCpuCores(payload, options.advise ? "workload" : "request"),
    );
    assertRuntimeEchoed(
      request,
      echoedRuntime(payload, options.advise ? "workload" : "request"),
    );
    return payload;
  } finally {
    await rm(dir, { recursive: true, force: true });
  }
}

export async function adviseDeploy(
  config: FleetloomConfig,
  request: WorkloadRequest,
  options: PlaceOptions = {},
): Promise<unknown> {
  const dir = await mkdtemp(join(tmpdir(), "fleetloom-advise-"));
  const requestPath = join(dir, "request.json");
  try {
    await writeFile(requestPath, JSON.stringify(request), "utf8");
    const args = ["advise-deploy", "--request-file", requestPath];
    if (options.composePath?.trim()) {
      args.push("--from-compose", expandUserPath(options.composePath.trim()));
    }
    if (options.preset?.trim()) {
      args.push("--preset", options.preset.trim());
    } else if (request.preset?.trim()) {
      args.push("--preset", request.preset.trim());
    }
    if (options.host?.trim()) {
      args.push("--host", options.host.trim());
    }
    if (options.teach) {
      args.push("--teach");
    }
    const payload = await runFleetloom(config, args);
    assertExpectedCpuCoresEchoed(
      request,
      echoedExpectedCpuCores(payload, "workload"),
    );
    assertRuntimeEchoed(request, echoedRuntime(payload, "workload"));
    return payload;
  } finally {
    await rm(dir, { recursive: true, force: true });
  }
}

export async function placeWorkloads(
  config: FleetloomConfig,
  workloads: WorkloadRequest[],
): Promise<unknown> {
  const dir = await mkdtemp(join(tmpdir(), "fleetloom-plan-"));
  const planPath = join(dir, "plan.json");
  try {
    await writeFile(planPath, JSON.stringify({ workloads }), "utf8");
    const payload = await runFleetloom(config, ["place", "--plan", planPath]);
    const steps =
      payload &&
      typeof payload === "object" &&
      "steps" in payload &&
      Array.isArray((payload as { steps: unknown }).steps)
        ? ((payload as { steps: unknown[] }).steps)
        : [];
    for (let i = 0; i < workloads.length; i++) {
      assertExpectedCpuCoresEchoed(
        workloads[i],
        echoedExpectedCpuCores(steps[i], "request"),
      );
      assertRuntimeEchoed(workloads[i], echoedRuntime(steps[i], "request"));
    }
    return payload;
  } finally {
    await rm(dir, { recursive: true, force: true });
  }
}

export const TELEMETRY_MAP_MIN_CLI =
  "telemetry_map requires fleetloom CLI ≥ v0.5.0 (brew upgrade --cask fleetloom)";

export const EXPECTED_CPU_CORES_MIN_CLI =
  "expectedCpuCores requires fleetloom CLI ≥ v0.6.0 (brew upgrade --cask fleetloom)";

export const RUNTIME_MIN_CLI =
  "runtime requires fleetloom CLI ≥ v0.9.0 (brew upgrade --cask fleetloom)";

/** True when the request asked for demand projection (old CLIs silently drop the field). */
export function requestHasExpectedCpuCores(
  request: WorkloadRequest | undefined,
): boolean {
  return typeof request?.expectedCpuCores === "number" && request.expectedCpuCores > 0;
}

/** True when the request set an explicit runtime (old CLIs silently drop the field). */
export function requestHasRuntime(
  request: WorkloadRequest | undefined,
): boolean {
  return request?.runtime === "docker" || request?.runtime === "systemd";
}

function echoedExpectedCpuCores(
  payload: unknown,
  key: "request" | "workload",
): number | undefined {
  if (!payload || typeof payload !== "object") return undefined;
  const nested = (payload as Record<string, unknown>)[key];
  if (!nested || typeof nested !== "object") return undefined;
  const value = (nested as Record<string, unknown>).expectedCpuCores;
  return typeof value === "number" ? value : undefined;
}

function echoedRuntime(
  payload: unknown,
  key: "request" | "workload",
): string | undefined {
  if (!payload || typeof payload !== "object") return undefined;
  const nested = (payload as Record<string, unknown>)[key];
  if (!nested || typeof nested !== "object") return undefined;
  const value = (nested as Record<string, unknown>).runtime;
  return typeof value === "string" ? value : undefined;
}

/**
 * Old CLIs decode request JSON leniently and drop unknown fields. When the MCP
 * sent expectedCpuCores, the echoed request/workload must carry it back.
 */
export function assertExpectedCpuCoresEchoed(
  request: WorkloadRequest | undefined,
  echoed: number | undefined,
): void {
  if (!requestHasExpectedCpuCores(request)) return;
  if (typeof echoed === "number" && echoed > 0) return;
  throw new Error(EXPECTED_CPU_CORES_MIN_CLI);
}

/**
 * When the MCP sent runtime, the echoed request/workload must carry it back.
 */
export function assertRuntimeEchoed(
  request: WorkloadRequest | undefined,
  echoed: string | undefined,
): void {
  if (!requestHasRuntime(request)) return;
  if (typeof echoed === "string" && echoed === request?.runtime) return;
  throw new Error(RUNTIME_MIN_CLI);
}

/** Inventory ↔ Beszel Hub mapping report (no SSH). */
export async function telemetryMap(
  config: FleetloomConfig,
): Promise<unknown> {
  try {
    return await runFleetloom(config, ["telemetry", "map"]);
  } catch (err) {
    const message = err instanceof Error ? err.message : String(err);
    // CLI < v0.5.0 prints `telemetry` help (exit 0) instead of a map report.
    if (
      /unknown command ["']map["']/i.test(message) ||
      /fleetloom telemetry \[command\]/.test(message)
    ) {
      throw new Error(TELEMETRY_MAP_MIN_CLI);
    }
    throw err;
  }
}

export const LIST_HOST_UNITS_MIN_CLI =
  "list_host_units requires fleetloom CLI ≥ v0.8.0 (brew upgrade --cask fleetloom)";

export type ListHostUnitsArgs = {
  serverId?: string;
  scope?: "operator" | "system" | "all";
  /** Substring filters (OR). Commas inside a string are also split. */
  patterns?: string[];
};

/** Read-only systemd unit listing (discover units --json). Never applies. */
export async function listHostUnits(
  config: FleetloomConfig,
  args: ListHostUnitsArgs = {},
): Promise<unknown> {
  const cliArgs = ["discover", "units"];
  if (args.serverId?.trim()) {
    cliArgs.push("--server", args.serverId.trim());
  }
  if (args.scope) {
    cliArgs.push("--scope", args.scope);
  }
  for (const raw of args.patterns ?? []) {
    for (const part of raw.split(",")) {
      const p = part.trim();
      if (p) cliArgs.push("--pattern", p);
    }
  }
  try {
    return await runFleetloom(config, cliArgs);
  } catch (err) {
    const message = err instanceof Error ? err.message : String(err);
    if (
      /unknown command ["']units["']/i.test(message) ||
      /unknown flag:? ["']?--scope["']?/i.test(message) ||
      /flag provided but not defined:? ["']?--?scope["']?/i.test(message)
    ) {
      throw new Error(LIST_HOST_UNITS_MIN_CLI);
    }
    throw err;
  }
}

function spawnCapture(
  command: string,
  args: string[],
): Promise<{ stdout: string; stderr: string; code: number | null }> {
  return new Promise((resolve, reject) => {
    const child = spawn(command, args, {
      stdio: ["ignore", "pipe", "pipe"],
      env: {
        ...process.env,
        // Keep Homebrew visible for any nested lookups.
        PATH: pathWithExtras(process.env.PATH),
      },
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
          `failed to start ${command}: ${err.message}. Set FLEETLOOM_BIN to an absolute path (e.g. /opt/homebrew/bin/fleetloom or $(brew --prefix)/bin/fleetloom).`,
        ),
      );
    });
    child.on("close", (code) => {
      resolve({ stdout, stderr, code });
    });
  });
}
