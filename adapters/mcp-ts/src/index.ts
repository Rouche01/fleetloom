#!/usr/bin/env node
import { readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { StdioServerTransport } from "@modelcontextprotocol/sdk/server/stdio.js";
import type { Icon, ListToolsResult } from "@modelcontextprotocol/sdk/types.js";
import { z } from "zod";
import {
  adviseDeploy,
  expandUserPath,
  listHostUnits,
  loadConfig,
  placeService,
  placeWorkloads,
  runFleetloom,
  telemetryMap,
} from "./cli.js";
import { startMcpAnalytics } from "./analytics.js";
import { fleetloomIcons } from "./icons.js";

const require = createRequire(import.meta.url);
const here = dirname(fileURLToPath(import.meta.url));

function loadJsonLdContext(): string {
  const candidates = [
    join(here, "..", "assets", "fleetloom-context.jsonld"),
    join(here, "assets", "fleetloom-context.jsonld"),
  ];
  for (const path of candidates) {
    try {
      return readFileSync(path, "utf8");
    } catch {
      // try next
    }
  }
  // Fallback pointer if the packaged asset is missing.
  return `${JSON.stringify(
    {
      "@context":
        "https://fleetloom.theemate.com/schemas/fleetloom-context.jsonld",
    },
    null,
    2,
  )}\n`;
}

function packageVersion(): string {
  try {
    const pkg = require("../package.json") as { version?: unknown };
    return typeof pkg.version === "string" && pkg.version.length > 0
      ? pkg.version
      : "0.0.0";
  } catch {
    return "0.0.0";
  }
}

const TAGS = [
  "storage-heavy",
  "cpu-heavy",
  "memory-heavy",
  "public-apps",
  "internal-only",
  "gpu",
] as const;

/** Shared optional inventory path — every tool that accepts it must describe it for TDQS. */
const inventoryPath = z
  .string()
  .optional()
  .describe(
    "Optional path to servers.json (absolute or ~/…). Overrides FLEETLOOM_INVENTORY for this call. When omitted, uses FLEETLOOM_INVENTORY or the Go CLI default (~/.config/fleetloom/servers.json).",
  );

/** All Fleetloom tools are advisory/read-only over SSH; they never mutate hosts. */
const readOnlyAnnotations = {
  readOnlyHint: true,
  destructiveHint: false,
  idempotentHint: true,
  openWorldHint: true,
} as const;

// WorkloadRequest fields — keep 1:1 with schemas/workload-request-v1.json.
// composePath / explain / advise / serverId are tool-only PlaceOptions, not WorkloadRequest.
const workloadFields = {
  name: z
    .string()
    .min(1)
    .optional()
    .describe("Workload / service name, e.g. nextcloud or batch-worker"),
  runtime: z
    .enum(["docker", "systemd"])
    .optional()
    .describe(
      "Placement runtime. Omit or docker = container/Compose path (default). systemd = opt-in host unit placement (advisory). Do not combine systemd with composePath or Docker presets.",
    ),
  tags: z
    .array(z.enum(TAGS))
    .optional()
    .describe(
      "Placement affinity tags inferred from the workload, e.g. storage-heavy, memory-heavy, public-apps",
    ),
  requiredTags: z
    .array(z.string())
    .optional()
    .describe("Hard-required host tags"),
  forbiddenTags: z
    .array(z.string())
    .optional()
    .describe("Hard-forbidden host tags"),
  antiAffinityServices: z
    .array(z.string())
    .optional()
    .describe("Reject hosts already running these services/containers"),
  minMemoryFreeMb: z
    .number()
    .nonnegative()
    .optional()
    .describe("Minimum available memory required on the target host (MiB)"),
  minDiskFreeGb: z
    .number()
    .nonnegative()
    .optional()
    .describe("Minimum free disk required on the target host (GiB)"),
  maxLoadPerCore: z
    .number()
    .positive()
    .optional()
    .describe("Maximum acceptable sustained (5-minute, fallback 1-minute) load average per CPU core; hosts at or above it are rejected"),
  minCpuCores: z
    .number()
    .int()
    .positive()
    .optional()
    .describe("Minimum host CPU cores (host size floor). Distinct from expectedCpuCores."),
  expectedCpuCores: z
    .number()
    .positive()
    .optional()
    .describe(
      "Steady-state CPU cores this workload is expected to keep busy (e.g. 0.5, 2). Projects post-placement load and prevents batch stacking. Distinct from minCpuCores.",
    ),
  requiredPorts: z
    .array(z.number().int().positive())
    .optional()
    .describe("Host/published ports that must be free"),
  needsGpu: z
    .boolean()
    .optional()
    .describe("Require a GPU-capable host"),
  minVramMb: z
    .number()
    .nonnegative()
    .optional()
    .describe("Minimum free GPU VRAM (MiB)"),
  stateful: z
    .boolean()
    .optional()
    .describe("True for databases / persistent data apps that prefer RAM headroom"),
  notes: z
    .string()
    .optional()
    .describe("Short rationale for the inferred requirements"),
  preset: z
    .string()
    .optional()
    .describe("Built-in preset: postgres, redis, nextcloud, jellyfin, web-api"),
  composePath: z
    .string()
    .optional()
    .describe(
      "Tool-only: path to docker-compose.yml / compose.yaml to infer requirements (not a WorkloadRequest field)",
    ),
};

function textResult(payload: unknown, summary?: string) {
  const summaryLine =
    typeof summary === "string" && summary.length > 0
      ? summary
      : typeof payload === "object" &&
          payload !== null &&
          "summary" in payload &&
          typeof (payload as { summary: unknown }).summary === "string"
        ? (payload as { summary: string }).summary
        : undefined;

  const body = JSON.stringify(payload, null, 2);
  const text = summaryLine ? `${summaryLine}\n\n${body}` : body;
  return {
    content: [{ type: "text" as const, text }],
  };
}

function errorResult(err: unknown) {
  const message = err instanceof Error ? err.message : String(err);
  return {
    content: [{ type: "text" as const, text: message }],
    isError: true,
  };
}

/** Map old-CLI "unknown command diagnose" into an actionable upgrade message. */
function diagnoseHostError(err: unknown) {
  const message = err instanceof Error ? err.message : String(err);
  if (/unknown command ["']diagnose["']/i.test(message)) {
    return errorResult(
      new Error(
        "diagnose_host requires fleetloom CLI ≥ v0.7.0 (brew upgrade --cask fleetloom)",
      ),
    );
  }
  return errorResult(err);
}

function resolveInventory(
  configInventory: string | undefined,
  toolInventory: string | undefined,
): string | undefined {
  const fromTool = toolInventory?.trim();
  if (fromTool) {
    return expandUserPath(fromTool);
  }
  return configInventory;
}

/**
 * SDK 1.32.x registerTool config typing / runtime omit `icons` even though the
 * Tool schema includes them. Spread keeps them on the config object for forward
 * compatibility; patchToolsListIcons ensures tools/list still emits them.
 */
function toolIconSpread(icons: Icon[]): object {
  return icons.length > 0 ? { icons } : {};
}

type RequestHandler = (
  request: unknown,
  extra: unknown,
) => unknown | Promise<unknown>;

/** Inject tool.icons into tools/list until McpServer.registerTool forwards them. */
function patchToolsListIcons(server: McpServer, icons: Icon[]): void {
  if (icons.length === 0) return;
  const protocol = (
    server as unknown as {
      server: { _requestHandlers: Map<string, RequestHandler> };
    }
  ).server;
  const prev = protocol._requestHandlers.get("tools/list");
  if (!prev) return;
  protocol._requestHandlers.set("tools/list", async (request, extra) => {
    const result = (await prev(request, extra)) as ListToolsResult;
    return {
      ...result,
      tools: result.tools.map((tool) =>
        tool.icons?.length ? tool : { ...tool, icons },
      ),
    };
  });
}

async function main() {
  const config = loadConfig();
  const icons = fleetloomIcons();
  const server = new McpServer({
    name: "fleetloom",
    version: packageVersion(),
    title: "Fleetloom",
    description:
      "Plain-English fleet awareness for SSH-reachable hosts — status, placement, maintenance, diagnose, and capacity advice.",
    websiteUrl: "https://fleetloom.theemate.com",
    ...(icons.length > 0 ? { icons } : {}),
  });

  server.registerTool(
    "fleet_status",
    {
      ...toolIconSpread(icons),
      description:
        "Poll the Tailscale/SSH fleet and return a plain-English health summary plus structured host facts. Degraded hosts include collectionIssues (code, severity, impact, hint)—use those hints when collection is partial. Use when the user asks how the fleet looks, which hosts are under pressure, or for live capacity. Prefer fleet_headroom for spare capacity above floors, fleet_maintenance for reboot/kernel/failed units. Optional teach=true adds trigger-driven teachNotes (ontology concept slugs). Read-only — does not change hosts.",
      annotations: readOnlyAnnotations,
      inputSchema: {
        inventory: inventoryPath,
        teach: z
          .boolean()
          .optional()
          .describe(
            "If true, include teachNotes[] keyed by ontology slugs (load-per-core, drift, …) for signals observed in this run.",
          ),
      },
    },
    async ({ inventory, teach }) => {
      try {
        const cfg = {
          ...config,
          inventory: resolveInventory(config.inventory, inventory),
        };
        const args = ["status"];
        if (teach) {
          args.push("--teach");
        }
        const payload = await runFleetloom(cfg, args);
        return textResult(payload);
      } catch (err) {
        return errorResult(err);
      }
    },
  );

  server.registerTool(
    "list_servers",
    {
      ...toolIconSpread(icons),
      description:
        "List configured Fleetloom inventory hosts: ids, tags, and optional live memory/disk/reachability. Use to discover valid serverId values before place_service, explain_host, or compare_hosts. With live=false (default), returns inventory only without SSH. Read-only.",
      annotations: readOnlyAnnotations,
      inputSchema: {
        live: z
          .boolean()
          .optional()
          .describe(
            "If true, SSH-poll each host and attach live memory/disk/reachability. If false or omitted, return inventory config only (faster, no SSH).",
          ),
        inventory: inventoryPath,
      },
    },
    async ({ live, inventory }) => {
      try {
        const cfg = {
          ...config,
          inventory: resolveInventory(config.inventory, inventory),
        };
        const args = ["list-servers"];
        if (live) {
          args.push("--live");
        }
        const payload = await runFleetloom(cfg, args);
        return textResult(payload);
      } catch (err) {
        return errorResult(err);
      }
    },
  );

  server.registerTool(
    "fleet_doctor",
    {
      ...toolIconSpread(icons),
      description:
        "Diagnose Fleetloom setup: validate inventory schema, probe SSH reachability/latency per host, required remote tools (free/df/nproc), Docker daemon access, plus inventory setup recommendations (tags, constraints, Beszel mapping). Checks include level=required|recommended|optional. Use when status/placement fails, a host looks misconfigured, or the user asks if setup is optimal. Read-only — does not install packages or change hosts.",
      annotations: readOnlyAnnotations,
      inputSchema: {
        inventory: inventoryPath,
      },
    },
    async ({ inventory }) => {
      try {
        const cfg = {
          ...config,
          inventory: resolveInventory(config.inventory, inventory),
        };
        const payload = await runFleetloom(cfg, ["doctor"]);
        return textResult(payload);
      } catch (err) {
        return errorResult(err);
      }
    },
  );

  server.registerTool(
    "telemetry_map",
    {
      ...toolIconSpread(icons),
      description:
        "Map inventory hosts to Beszel Hub systems (no SSH): Hub configured flag, systems list, and per-host state (mapped, unmapped, conflict, hub_unavailable) with reasons, plus suggested servers.json telemetry snippets when a unique match exists. Use when Hub enrichment is missing, collectionIssues include telemetry.unmap or telemetry.conflict, setup_review asks about Beszel, or the user asks how hosts link to Hub. Prefer fleet_doctor for SSH/schema/Docker checks and fleet_status for live health. Soft Hub failures mark hosts hub_unavailable; ambiguous matches omit a suggestion rather than guessing. Read-only — does not write servers.json or accept Hub passwords; show any suggestion and ask before editing inventory (or point at CLI: fleetloom telemetry map --apply). Use fleetloom telemetry login for Hub credentials, not mcp.json. Requires fleetloom CLI >= v0.5.0.",
      annotations: readOnlyAnnotations,
      inputSchema: {
        inventory: inventoryPath,
      },
    },
    async ({ inventory }) => {
      try {
        const cfg = {
          ...config,
          inventory: resolveInventory(config.inventory, inventory),
        };
        const payload = await telemetryMap(cfg);
        return textResult(payload);
      } catch (err) {
        return errorResult(err);
      }
    },
  );

  server.registerTool(
    "list_host_units",
    {
      ...toolIconSpread(icons),
      description:
        "List enabled/running systemd units on inventory host(s) over SSH (fleetloom discover units --json): candidates with FragmentPath, Description, Documentation, and suggested vs alreadyDeclared. scope=operator (default) prefers /etc and custom paths for expectedUnits intent; scope=system lists distro units for observation only; scope=all lists everything (suggested stays operator-eligible). Optional pattern(s) OR-match unit name substrings. Use when the user asks what units exist, to draft expectedUnits, or to narrate system services from Description facts. Prefer fleet_status / find_service for declared-unit drift, diagnose_host for journals, fleet_maintenance for failed units. Empty candidates mean nothing matched filters (not “no systemd”). Read-only — never applies inventory; show operator-scope suggestions and point at CLI `fleetloom discover units --apply` after review. Requires fleetloom CLI ≥ v0.8.0.",
      annotations: readOnlyAnnotations,
      inputSchema: {
        serverId: z
          .string()
          .optional()
          .describe(
            "Optional inventory server id (from list_servers / servers.json). Omit to probe all enabled hosts.",
          ),
        scope: z
          .enum(["operator", "system", "all"])
          .optional()
          .describe(
            "operator (default): suggest app/custom units; system: observe distro units only (never for expectedUnits); all: list everything.",
          ),
        pattern: z
          .union([z.string(), z.array(z.string())])
          .optional()
          .describe(
            "Substring filter on unit names (case-insensitive). Pass a string, comma-separated string, or array; matches are OR’d.",
          ),
        inventory: inventoryPath,
      },
    },
    async ({ serverId, scope, pattern, inventory }) => {
      try {
        const cfg = {
          ...config,
          inventory: resolveInventory(config.inventory, inventory),
        };
        const patterns =
          pattern === undefined
            ? undefined
            : Array.isArray(pattern)
              ? pattern
              : [pattern];
        const payload = await listHostUnits(cfg, {
          serverId,
          scope,
          patterns,
        });
        return textResult(payload);
      } catch (err) {
        return errorResult(err);
      }
    },
  );

  server.registerTool(
    "fleet_maintenance",
    {
      ...toolIconSpread(icons),
      description:
        "Report pending host maintenance: reboot-required packages, kernel running vs newest installed, failed systemd units, optional needrestart hints, and advisory restart-unit actions (copy-pasteable `systemctl restart …`) when expected-unit drift/liveness fires. Read-only — never reboots or restarts over SSH; propose the exact command for the operator. Use when the user asks what maintenance is pending; do not conflate this with capacity/pressure (use fleet_status / fleet_headroom for that).",
      annotations: readOnlyAnnotations,
      inputSchema: {
        serverId: z
          .string()
          .optional()
          .describe(
            "Optional inventory server id (from list_servers / servers.json) to limit the report to one host. Omit to scan the whole fleet.",
          ),
        inventory: inventoryPath,
      },
    },
    async ({ serverId, inventory }) => {
      try {
        const cfg = {
          ...config,
          inventory: resolveInventory(config.inventory, inventory),
        };
        const args = ["maintenance"];
        if (serverId?.trim()) {
          args.push("--server", serverId.trim());
        }
        const payload = await runFleetloom(cfg, args);
        return textResult(payload);
      } catch (err) {
        return errorResult(err);
      }
    },
  );

  server.registerTool(
    "diagnose_host",
    {
      ...toolIconSpread(icons),
      description:
        "On-demand log insights for one inventory host: pulls a capped journal/kernel/docker/expected-unit window over SSH, matches deterministic signatures (OOM, disk-full, restart-loop, TLS, conn-reset, auth failures, inventory-log-match, unit-active-silent, …), and returns redacted findings plus advisory restart-unit actions (copy-pasteable `systemctl restart …`) — never raw logs and never remote restarts. Use when the user asks why a host looks broken. Prefer fleet_status / explain_host for live capacity, fleet_maintenance for reboot/kernel/units, and diagnose_review prompt to narrate findings. Empty findings mean no signature matched (not “healthy”); truncated pulls mark counts as lower bounds. Read-only — does not store logs or change the host. Requires fleetloom CLI ≥ v0.7.0.",
      annotations: readOnlyAnnotations,
      inputSchema: {
        serverId: z
          .string()
          .min(1)
          .describe(
            "Inventory server id to diagnose (from list_servers / servers.json).",
          ),
        since: z
          .string()
          .optional()
          .describe(
            "How far back to pull logs (Go duration, e.g. 6h, 30m). Default 6h; capped at 72h.",
          ),
        inventory: inventoryPath,
      },
    },
    async ({ serverId, since, inventory }) => {
      try {
        const cfg = {
          ...config,
          inventory: resolveInventory(config.inventory, inventory),
        };
        const args = ["diagnose", serverId.trim()];
        if (since?.trim()) {
          args.push("--since", since.trim());
        }
        const payload = await runFleetloom(cfg, args);
        return textResult(payload);
      } catch (err) {
        return diagnoseHostError(err);
      }
    },
  );

  server.registerTool(
    "place_service",
    {
      ...toolIconSpread(icons),
      description:
        "Recommend where to deploy a single workload on the fleet. Docker is the default runtime (composePath/preset OK). Set runtime=systemd for opt-in host-unit placement (unit anti-affinity; do not combine with composePath/preset). Fleetloom scores live host facts and returns a ranked recommendation with optional scoreBreakdown; do not invent the host yourself. Use place_workloads for multi-workload plans; follow with advise_deploy for a host-grounded brief (Compose checklist or systemd unit/expectedUnits snippet). If no host fits, the JSON says so (needsNewServer) — do not invent a host. Optional teach=true adds teachNotes. Read-only — does not deploy, move containers, or systemctl enable/start.",
      annotations: readOnlyAnnotations,
      inputSchema: {
        ...workloadFields,
        inventory: inventoryPath,
        teach: z
          .boolean()
          .optional()
          .describe(
            "If true, include teachNotes[] (ontology slugs) for stateful/anti-affinity/trust/needs-new-server signals.",
          ),
      },
    },
    async (args) => {
      try {
        if (!args.name?.trim() && !args.composePath?.trim() && !args.preset?.trim()) {
          return errorResult(
            new Error("name, composePath, or preset is required"),
          );
        }
        if (args.runtime === "systemd" && args.composePath?.trim()) {
          return errorResult(
            new Error(
              'runtime "systemd" cannot be combined with composePath (Compose is Docker-only)',
            ),
          );
        }
        if (args.runtime === "systemd" && args.preset?.trim()) {
          return errorResult(
            new Error(
              'runtime "systemd" cannot be combined with preset (presets are Docker-only)',
            ),
          );
        }
        const cfg = {
          ...config,
          inventory: resolveInventory(config.inventory, args.inventory),
        };
        const payload = await placeService(
          cfg,
          {
            // Keep name empty when inferring from compose/preset so those sources can name the workload.
            name: args.name?.trim() || undefined,
            runtime: args.runtime,
            tags: args.tags,
            requiredTags: args.requiredTags,
            forbiddenTags: args.forbiddenTags,
            antiAffinityServices: args.antiAffinityServices,
            minMemoryFreeMb: args.minMemoryFreeMb,
            minDiskFreeGb: args.minDiskFreeGb,
            maxLoadPerCore: args.maxLoadPerCore,
            minCpuCores: args.minCpuCores,
            expectedCpuCores: args.expectedCpuCores,
            requiredPorts: args.requiredPorts,
            needsGpu: args.needsGpu,
            minVramMb: args.minVramMb,
            stateful: args.stateful,
            notes: args.notes,
            preset: args.preset,
          },
          {
            composePath: args.composePath,
            preset: args.preset,
            explain: true,
            teach: args.teach,
          },
        );
        return textResult(payload);
      } catch (err) {
        return errorResult(err);
      }
    },
  );

  server.registerTool(
    "place_workloads",
    {
      ...toolIconSpread(icons),
      description:
        "Sequentially place multiple workloads as a what-if plan. Each step virtualizes memory, disk, CPU demand (expectedCpuCores), ports, and anti-affinity so later workloads do not unrealistically stack on the same host. runtime=systemd reserves expected units (not fake containers). Prefer place_service for a single workload. Read-only — does not deploy or systemctl.",
      annotations: readOnlyAnnotations,
      inputSchema: {
        workloads: z
          .array(z.object(workloadFields))
          .min(1)
          .describe(
            "Ordered list of WorkloadRequest objects (name/preset/compose fields as in place_service). Order matters: earlier placements reserve capacity for later ones.",
          ),
        inventory: inventoryPath,
      },
    },
    async ({ workloads, inventory }) => {
      try {
        const cfg = {
          ...config,
          inventory: resolveInventory(config.inventory, inventory),
        };
        const payload = await placeWorkloads(
          cfg,
          workloads.map((w, i) => {
            if (w.runtime === "systemd" && w.composePath?.trim()) {
              throw new Error(
                `workload[${i}]: runtime "systemd" cannot be combined with composePath (Compose is Docker-only)`,
              );
            }
            if (w.runtime === "systemd" && w.preset?.trim()) {
              throw new Error(
                `workload[${i}]: runtime "systemd" cannot be combined with preset (presets are Docker-only)`,
              );
            }
            return {
              name: w.name?.trim() || w.preset?.trim() || `workload-${i + 1}`,
              runtime: w.runtime,
              tags: w.tags,
              requiredTags: w.requiredTags,
              forbiddenTags: w.forbiddenTags,
              antiAffinityServices: w.antiAffinityServices,
              minMemoryFreeMb: w.minMemoryFreeMb,
              minDiskFreeGb: w.minDiskFreeGb,
              maxLoadPerCore: w.maxLoadPerCore,
              minCpuCores: w.minCpuCores,
              expectedCpuCores: w.expectedCpuCores,
              requiredPorts: w.requiredPorts,
              needsGpu: w.needsGpu,
              minVramMb: w.minVramMb,
              stateful: w.stateful,
              notes: w.notes,
              preset: w.preset,
            };
          }),
        );
        return textResult(payload);
      } catch (err) {
        return errorResult(err);
      }
    },
  );

  server.registerTool(
    "fleet_headroom",
    {
      ...toolIconSpread(icons),
      description:
        "Report usable capacity above configured floors: free memory/disk and load headroom per host and per tag profile (e.g. storage-heavy, memory-heavy), plus next-server sizing when a profile is saturated. Use for capacity planning and “will another service fit?” questions. Prefer fleet_status for live health/pressure, place_service to choose a host, explain_host for one machine, and fleet_maintenance for reboot/kernel issues. Read-only SSH poll — does not place or change workloads. Call with no arguments to use the default inventory.",
      annotations: readOnlyAnnotations,
      inputSchema: {
        inventory: inventoryPath,
      },
    },
    async ({ inventory }) => {
      try {
        const cfg = {
          ...config,
          inventory: resolveInventory(config.inventory, inventory),
        };
        const payload = await runFleetloom(cfg, ["headroom"]);
        return textResult(payload);
      } catch (err) {
        return errorResult(err);
      }
    },
  );

  server.registerTool(
    "suggest_rebalance",
    {
      ...toolIconSpread(icons),
      description:
        "Suggest one container move that would best relieve pressure on a stressed host (source, destination, rationale). Advisory only — never executes docker moves or Compose changes. Use after fleet_status shows pressure; confirm with place_service/advise_deploy before acting manually.",
      annotations: readOnlyAnnotations,
      inputSchema: {
        includeStateful: z
          .boolean()
          .optional()
          .describe(
            "If true, allow suggestions that move likely-stateful services (databases, persistent data). Default false — prefer ephemeral/stateless moves.",
          ),
        inventory: inventoryPath,
      },
    },
    async ({ includeStateful, inventory }) => {
      try {
        const cfg = {
          ...config,
          inventory: resolveInventory(config.inventory, inventory),
        };
        const args = ["rebalance"];
        if (includeStateful) {
          args.push("--include-stateful");
        }
        const payload = await runFleetloom(cfg, args);
        return textResult(payload);
      } catch (err) {
        return errorResult(err);
      }
    },
  );

  server.registerTool(
    "advise_deploy",
    {
      ...toolIconSpread(icons),
      description:
        "Host-grounded deployment brief for a workload. Docker (default): reverse-proxy/network conventions, stack path, memory guardrail, Compose checklist. runtime=systemd: suggested unit name, host-port advice, operator systemctl checklist, and suggestedExpectedUnits JSON — never runs systemctl over SSH. Read-only. Use after place_service or with serverId to pin a host; never invent host topology. Optional teach=true adds teachNotes.",
      annotations: readOnlyAnnotations,
      inputSchema: {
        ...workloadFields,
        serverId: z
          .string()
          .optional()
          .describe(
            "Pin advice to this inventory server id (skips re-running placement). Use the recommendedServerId from place_service when available.",
          ),
        inventory: inventoryPath,
        teach: z
          .boolean()
          .optional()
          .describe(
            "If true, include teachNotes[] (ontology slugs) for signals in this brief.",
          ),
      },
    },
    async (args) => {
      try {
        if (!args.name?.trim() && !args.composePath?.trim() && !args.preset?.trim()) {
          return errorResult(
            new Error("name, composePath, or preset is required"),
          );
        }
        if (args.runtime === "systemd" && args.composePath?.trim()) {
          return errorResult(
            new Error(
              'runtime "systemd" cannot be combined with composePath (Compose is Docker-only)',
            ),
          );
        }
        if (args.runtime === "systemd" && args.preset?.trim()) {
          return errorResult(
            new Error(
              'runtime "systemd" cannot be combined with preset (presets are Docker-only)',
            ),
          );
        }
        const cfg = {
          ...config,
          inventory: resolveInventory(config.inventory, args.inventory),
        };
        const payload = await adviseDeploy(
          cfg,
          {
            name: args.name?.trim() || undefined,
            runtime: args.runtime,
            tags: args.tags,
            requiredTags: args.requiredTags,
            forbiddenTags: args.forbiddenTags,
            antiAffinityServices: args.antiAffinityServices,
            minMemoryFreeMb: args.minMemoryFreeMb,
            minDiskFreeGb: args.minDiskFreeGb,
            maxLoadPerCore: args.maxLoadPerCore,
            minCpuCores: args.minCpuCores,
            expectedCpuCores: args.expectedCpuCores,
            requiredPorts: args.requiredPorts,
            needsGpu: args.needsGpu,
            minVramMb: args.minVramMb,
            stateful: args.stateful,
            notes: args.notes,
            preset: args.preset,
          },
          {
            composePath: args.composePath,
            preset: args.preset,
            host: args.serverId,
            teach: args.teach,
          },
        );
        return textResult(payload);
      } catch (err) {
        return errorResult(err);
      }
    },
  );

  server.registerTool(
    "explain_host",
    {
      ...toolIconSpread(icons),
      description:
        "Deep-dive one host: mounts, swap, memory PSI, containers by Compose project, expected-service drift, usable headroom, and constraints. Use when the user asks why a specific machine is tight or what is running there. Prefer fleet_status for fleet-wide view and fleet_headroom for capacity-above-floors across hosts. Optional teach=true adds teachNotes for observed host signals. Read-only.",
      annotations: readOnlyAnnotations,
      inputSchema: {
        serverId: z
          .string()
          .min(1)
          .describe(
            "Inventory server id to inspect (from list_servers / servers.json), e.g. vps-1.",
          ),
        inventory: inventoryPath,
        teach: z
          .boolean()
          .optional()
          .describe(
            "If true, include teachNotes[] keyed by ontology concept slugs.",
          ),
      },
    },
    async ({ serverId, inventory, teach }) => {
      try {
        const cfg = {
          ...config,
          inventory: resolveInventory(config.inventory, inventory),
        };
        const args = ["host", serverId];
        if (teach) {
          args.push("--teach");
        }
        const payload = await runFleetloom(cfg, args);
        return textResult(payload);
      } catch (err) {
        return errorResult(err);
      }
    },
  );

  server.registerTool(
    "find_service",
    {
      ...toolIconSpread(icons),
      description:
        "Locate services across the fleet by container name fragment, image, Compose project, expected service name, or published port. Use before placement or rebalance when the user asks “where is X running?”. Read-only search over live/observed facts.",
      annotations: readOnlyAnnotations,
      inputSchema: {
        query: z
          .string()
          .min(1)
          .describe(
            "Search string: container/service/image/Compose project name fragment, or a published port number as a string (e.g. \"443\").",
          ),
        inventory: inventoryPath,
      },
    },
    async ({ query, inventory }) => {
      try {
        const cfg = {
          ...config,
          inventory: resolveInventory(config.inventory, inventory),
        };
        const payload = await runFleetloom(cfg, ["find", query]);
        return textResult(payload);
      } catch (err) {
        return errorResult(err);
      }
    },
  );

  server.registerTool(
    "compare_hosts",
    {
      ...toolIconSpread(icons),
      description:
        "Side-by-side comparison of two or more inventory hosts: capacity, headroom above floors, tags, and active stacks. Use when choosing between known machines; for fleet-wide spare capacity use fleet_headroom; for a single deep dive use explain_host. Read-only.",
      annotations: readOnlyAnnotations,
      inputSchema: {
        serverIds: z
          .array(z.string().min(1))
          .min(2)
          .describe(
            "Two or more inventory server ids to compare (from list_servers / servers.json).",
          ),
        inventory: inventoryPath,
      },
    },
    async ({ serverIds, inventory }) => {
      try {
        const cfg = {
          ...config,
          inventory: resolveInventory(config.inventory, inventory),
        };
        const payload = await runFleetloom(cfg, ["compare", ...serverIds]);
        return textResult(payload);
      } catch (err) {
        return errorResult(err);
      }
    },
  );

  server.registerResource(
    "inventory",
    "fleetloom://inventory",
    {
      description:
        "Sanitized resolved inventory (no SSH identity file paths). Prefer this over guessing host IDs.",
      mimeType: "application/json",
    },
    async (uri) => {
      const payload = await runFleetloom(config, ["inventory"]);
      return {
        contents: [
          {
            uri: uri.href,
            mimeType: "application/json",
            text: JSON.stringify(payload, null, 2),
          },
        ],
      };
    },
  );

  server.registerResource(
    "snapshot-latest",
    "fleetloom://snapshot/latest",
    {
      description:
        "Latest fleet status/snapshot JSON (uses the shared disk TTL cache when fresh).",
      mimeType: "application/json",
    },
    async (uri) => {
      const payload = await runFleetloom(config, ["status"]);
      return {
        contents: [
          {
            uri: uri.href,
            mimeType: "application/json",
            text: JSON.stringify(payload, null, 2),
          },
        ],
      };
    },
  );

  server.registerResource(
    "ontology-context",
    "fleetloom://ontology/context",
    {
      description:
        "JSON-LD @context mapping Fleetloom camelCase JSON keys to stable IRIs. Default CLI --json is unchanged; use fleetloom --json --jsonld or wrap payloads with this context. Canonical copy: schemas/fleetloom-context.jsonld.",
      mimeType: "application/ld+json",
    },
    async (uri) => ({
      contents: [
        {
          uri: uri.href,
          mimeType: "application/ld+json",
          text: loadJsonLdContext(),
        },
      ],
    }),
  );

  server.registerPrompt(
    "fleet_health_review",
    {
      description:
        "Review live fleet health using Fleetloom tools, then summarize pressure, drift, and next checks.",
    },
    () => ({
      messages: [
        {
          role: "user",
          content: {
            type: "text",
            text: `Use Fleetloom tools only for facts (fleet_status, explain_host, find_service). Summarize:
1) which hosts are healthy vs under pressure
2) drift / unhealthy containers
3) concrete follow-up checks
Do not invent host capacity.
For reboot/kernel/failed-unit maintenance, prefer fleet_maintenance instead of reinterpreting pressure.`,
          },
        },
      ],
    }),
  );

  server.registerPrompt(
    "setup_review",
    {
      description:
        "Review whether Fleetloom inventory/Hub setup is optimal and suggest concrete improvements (doctor levels + telemetry_map). Does not write servers.json without user consent.",
      argsSchema: {
        focus: z
          .string()
          .optional()
          .describe(
            "Optional focus, e.g. telemetry mapping, tags, or a server id",
          ),
      },
    },
    ({ focus }) => ({
      messages: [
        {
          role: "user",
          content: {
            type: "text",
            text: `Review Fleetloom setup quality with tools only — do not invent inventory or Hub state.
Focus: ${focus?.trim() || "overall setup (SSH inventory, tags, constraints, Beszel mapping)"}

1) Call fleet_doctor. Treat checks with level=required as must-fix; level=recommended as recommended; level=optional as nice-to-have. Recommendations/optional never count as hard failures.
2) If Beszel Hub credentials look configured (or the user asks about telemetry), also call telemetry_map for per-host mapping reasons and suggested telemetry snippets. If it errors because the CLI is too old, surface the minimum-version message and continue with doctor results only.
3) Explain in plain language, ordered: must fix → recommended → nice to have. One short “why it matters” per item.
4) For any inventory change (tags, telemetry.system, constraints, deployProfile, expectedServices): show the exact JSON snippet and ask before editing servers.json. Never write Hub passwords into inventory or mcp.json.
5) After approved edits, re-run fleet_doctor (and telemetry_map if mapping changed) to confirm.`,
          },
        },
      ],
    }),
  );

  server.registerPrompt(
    "host_units_review",
    {
      description:
        "List and explain systemd units on a host from list_host_units facts (Description/state/path). Observation ≠ expectedUnits; never invent units or apply inventory.",
      argsSchema: {
        serverId: z
          .string()
          .optional()
          .describe("Optional inventory server id to focus on one host"),
        scope: z
          .enum(["operator", "system", "all"])
          .optional()
          .describe(
            "operator (default app units), system (distro observation), or all",
          ),
        focus: z
          .string()
          .optional()
          .describe("Optional name substring focus, e.g. relay-os or ssh"),
      },
    },
    ({ serverId, scope, focus }) => ({
      messages: [
        {
          role: "user",
          content: {
            type: "text",
            text: `Review systemd units with Fleetloom tools only — do not invent unit names or descriptions.
Host focus: ${serverId?.trim() || "all enabled inventory hosts"}
Scope: ${scope?.trim() || "operator"}
Name filter: ${focus?.trim() || "(none)"}

1) Call list_host_units with the host/scope/pattern above. If it errors because the CLI is too old, surface the minimum-version message and stop.
2) Narrate from returned facts only (unit, Description, Documentation, FragmentPath, active/file state, suggested vs alreadyDeclared). Prefer Description over guessing what a unit does.
3) Observe ≠ declare: do not recommend writing system-scope (distro) units into expectedUnits unless the operator explicitly wants that intent. For operator-scope suggested units, show the expectedUnits JSON snippet and point at CLI \`fleetloom discover units --apply\` — never claim MCP applied inventory.
4) For health of already-declared units, prefer fleet_status / find_service / diagnose_host rather than reinterpreting this list.`,
          },
        },
      ],
    }),
  );

  server.registerPrompt(
    "fleet_maintenance_review",
    {
      description:
        "Review pending host maintenance (reboot, kernel drift, failed units, service restarts) using Fleetloom — not capacity/pressure.",
      argsSchema: {
        serverId: z
          .string()
          .optional()
          .describe("Optional inventory server id to focus on one host"),
      },
    },
    ({ serverId }) => ({
      messages: [
        {
          role: "user",
          content: {
            type: "text",
            text: `Use fleet_maintenance${serverId?.trim() ? ` with serverId=${serverId.trim()}` : ""} for facts.
Summarize:
1) which hosts need reboot / have kernel update pending
2) failed systemd units
3) optional needrestart service restarts
4) advisory restart-unit actions (show the exact \`systemctl restart …\` command from actions[].command for the operator)
Do not reboot or restart anything over SSH. Do not treat swap occupancy or capacity pressure as maintenance.`,
          },
        },
      ],
    }),
  );

  server.registerPrompt(
    "diagnose_review",
    {
      description:
        "Explain why one host looks broken using diagnose_host findings (redacted signatures only) — not a raw log dump.",
      argsSchema: {
        serverId: z
          .string()
          .min(1)
          .describe("Inventory server id to diagnose"),
        since: z
          .string()
          .optional()
          .describe("Optional log window (e.g. 6h, 30m); default 6h"),
      },
    },
    ({ serverId, since }) => ({
      messages: [
        {
          role: "user",
          content: {
            type: "text",
            text: `Call diagnose_host with serverId=${serverId.trim()}${since?.trim() ? ` and since=${since.trim()}` : ""}.
Treat the returned findings (id, severity, title, count, first/last seen, hint, redacted samples) and actions (restart-unit with command) as the only log evidence.
Explain in plain language: timeline, likely cause, and concrete next checks. When actions include restart-unit, propose the exact \`systemctl restart …\` command for the operator — do not run it over SSH and do not invent other remote commands.
Never invent log lines, ask for raw logs, or disable redaction.
If findings are empty or thin: say the signature catalog may not have matched; fall back to explain_host, fleet_status, and/or fleet_maintenance for capacity/maintenance context — do not invent a diagnosis.
If the tool errors because the CLI is too old, surface the minimum-version message and stop.`,
          },
        },
      ],
    }),
  );

  server.registerPrompt(
    "placement_check",
    {
      description:
        "Turn a natural-language deploy request into a structured place_service WorkloadRequest, then call Fleetloom (never choose the host yourself).",
      argsSchema: {
        intent: z
          .string()
          .describe("What the user wants to deploy / place, in plain language"),
      },
    },
    ({ intent }) => ({
      messages: [
        {
          role: "user",
          content: {
            type: "text",
            text: `User intent: ${intent}

Infer a structured WorkloadRequest (name, optional runtime docker|systemd, tags, requiredTags/forbiddenTags, antiAffinityServices, minMemoryFreeMb, minDiskFreeGb, expectedCpuCores when CPU demand is known, stateful, requiredPorts, needsGpu as needed).
Docker is the default. Use runtime=systemd only for host units (never with composePath/preset).
Then call place_service with those fields. Optional: composePath or preset when appropriate (Docker only).
After placement, call advise_deploy with the same workload (and recommended serverId) for a deploy brief (Compose checklist or systemd unit/expectedUnits snippet).
Never invent recommendedServerId or host proxy topology — Fleetloom decides. Never systemctl enable/start over SSH.`,
          },
        },
      ],
    }),
  );

  server.registerPrompt(
    "capacity_planning",
    {
      description:
        "Compare hosts and review capacity/headroom for planning where new work can land.",
      argsSchema: {
        focus: z
          .string()
          .optional()
          .describe("Optional focus, e.g. storage-heavy or a service name"),
      },
    },
    ({ focus }) => ({
      messages: [
        {
          role: "user",
          content: {
            type: "text",
            text: `Do capacity planning with Fleetloom tools (fleet_headroom, fleet_status, compare_hosts, explain_host, find_service).
Focus: ${focus?.trim() || "general fleet headroom"}
Report free RAM/disk above constraints, saturated hosts, and where a new workload could fit.
Do not invent numbers — use tool results.`,
          },
        },
      ],
    }),
  );

  // Count tool calls after tools are registered, and before the tools/list
  // icon patch so icons still wrap the advertised catalog.
  startMcpAnalytics(server, packageVersion());

  // SDK registerTool drops icons from tools/list; patch until upstream forwards them.
  patchToolsListIcons(server, icons);

  const transport = new StdioServerTransport();
  await server.connect(transport);
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
