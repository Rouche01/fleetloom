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
  loadConfig,
  placeService,
  placeWorkloads,
  runFleetloom,
} from "./cli.js";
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

// WorkloadRequest fields — keep 1:1 with schemas/workload-request-v1.json.
// composePath / explain / advise / serverId are tool-only PlaceOptions, not WorkloadRequest.
const workloadFields = {
  name: z
    .string()
    .min(1)
    .optional()
    .describe("Workload / service name, e.g. nextcloud or batch-worker"),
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
    .describe("Maximum acceptable 1-minute load average per CPU core"),
  minCpuCores: z
    .number()
    .int()
    .positive()
    .optional()
    .describe("Minimum host CPU cores"),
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
      "Plain-English fleet awareness for SSH-reachable hosts — status, placement, maintenance, and capacity advice.",
    websiteUrl: "https://fleetloom.theemate.com",
    ...(icons.length > 0 ? { icons } : {}),
  });

  server.registerTool(
    "fleet_status",
    {
      ...toolIconSpread(icons),
      description:
        "Poll the Tailscale/SSH fleet and return a plain-English health summary plus structured host facts. Degraded hosts include collectionIssues (code, severity, impact, hint)—use those hints when collection is partial. Use when the user asks how the fleet looks, which hosts are under pressure, or for live capacity. Optional teach=true adds trigger-driven teachNotes (ontology concept slugs).",
      inputSchema: {
        inventory: z
          .string()
          .optional()
          .describe(
            "Optional path to servers.json. Defaults to FLEETLOOM_INVENTORY or the Go CLI default (~/.config/fleetloom/servers.json).",
          ),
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
        "List configured Fleetloom servers, tags, and optional live capacity. Use to see known hosts before placement.",
      inputSchema: {
        live: z
          .boolean()
          .optional()
          .describe("If true, poll hosts and include memory/disk reachability."),
        inventory: z
          .string()
          .optional()
          .describe(
            "Optional path to servers.json. Defaults to FLEETLOOM_INVENTORY or the Go CLI default (~/.config/fleetloom/servers.json).",
          ),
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
        "Diagnose Fleetloom setup: validate inventory schema, probe SSH reachability/latency per host, required remote tools (free/df/nproc), and Docker daemon access. Use when status/placement fails or a host looks misconfigured.",
      inputSchema: {
        inventory: z
          .string()
          .optional()
          .describe(
            "Optional path to servers.json. Defaults to FLEETLOOM_INVENTORY or the Go CLI default (~/.config/fleetloom/servers.json).",
          ),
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
    "fleet_maintenance",
    {
      ...toolIconSpread(icons),
      description:
        "Report pending host maintenance: reboot-required packages, kernel running vs newest installed, failed systemd units, and optional needrestart service hints. Read-only — never reboots or restarts. Use when the user asks what maintenance is pending; do not conflate this with capacity/pressure.",
      inputSchema: {
        serverId: z
          .string()
          .optional()
          .describe("Optional inventory server id to limit the report to one host"),
        inventory: z
          .string()
          .optional()
          .describe(
            "Optional path to servers.json. Defaults to FLEETLOOM_INVENTORY or the Go CLI default (~/.config/fleetloom/servers.json).",
          ),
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
    "place_service",
    {
      ...toolIconSpread(icons),
      description:
        "Recommend where to deploy a workload on the fleet. Infer structured infra requirements (or pass composePath/preset). Fleetloom scores live host facts and returns a ranked recommendation with optional scoreBreakdown; do not invent the host yourself. Optional teach=true adds teachNotes for request/placement signals.",
      inputSchema: {
        ...workloadFields,
        inventory: z
          .string()
          .optional()
          .describe(
            "Optional path to servers.json. Defaults to FLEETLOOM_INVENTORY or the Go CLI default (~/.config/fleetloom/servers.json).",
          ),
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
        const cfg = {
          ...config,
          inventory: resolveInventory(config.inventory, args.inventory),
        };
        const payload = await placeService(
          cfg,
          {
            // Keep name empty when inferring from compose/preset so those sources can name the workload.
            name: args.name?.trim() || undefined,
            tags: args.tags,
            requiredTags: args.requiredTags,
            forbiddenTags: args.forbiddenTags,
            antiAffinityServices: args.antiAffinityServices,
            minMemoryFreeMb: args.minMemoryFreeMb,
            minDiskFreeGb: args.minDiskFreeGb,
            maxLoadPerCore: args.maxLoadPerCore,
            minCpuCores: args.minCpuCores,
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
        "Sequentially place multiple workloads (what-if plan). Each placement virtualizes capacity/ports/anti-affinity so later workloads do not stack onto the same host unrealistically.",
      inputSchema: {
        workloads: z
          .array(z.object(workloadFields))
          .min(1)
          .describe("Ordered list of WorkloadRequest objects"),
        inventory: z
          .string()
          .optional()
          .describe(
            "Optional path to servers.json. Defaults to FLEETLOOM_INVENTORY or the Go CLI default (~/.config/fleetloom/servers.json).",
          ),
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
          workloads.map((w, i) => ({
            name: w.name?.trim() || w.preset?.trim() || `workload-${i + 1}`,
            tags: w.tags,
            requiredTags: w.requiredTags,
            forbiddenTags: w.forbiddenTags,
            antiAffinityServices: w.antiAffinityServices,
            minMemoryFreeMb: w.minMemoryFreeMb,
            minDiskFreeGb: w.minDiskFreeGb,
            maxLoadPerCore: w.maxLoadPerCore,
            minCpuCores: w.minCpuCores,
            requiredPorts: w.requiredPorts,
            needsGpu: w.needsGpu,
            minVramMb: w.minVramMb,
            stateful: w.stateful,
            notes: w.notes,
            preset: w.preset,
          })),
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
        "Report usable capacity above configured constraints per host and tag profile, plus next-server sizing when profiles are saturated.",
      inputSchema: {
        inventory: z.string().optional(),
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
        "Suggest one read-only container move that best relieves pressure on a stressed host. Never executes changes.",
      inputSchema: {
        includeStateful: z
          .boolean()
          .optional()
          .describe("Allow suggesting moves of likely-stateful services"),
        inventory: z.string().optional(),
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
        "Host-grounded deployment brief for a workload: reverse-proxy/network conventions, stack path, memory guardrail, and pre-flight checklist. Read-only — does not deploy. Use after place_service or with serverId to pin a host. Write Compose/proxy files from this brief; never invent host topology. Optional teach=true adds teachNotes for proxy/storage/stateful signals.",
      inputSchema: {
        ...workloadFields,
        serverId: z
          .string()
          .optional()
          .describe("Pin advice to this inventory server id (skips placement)"),
        inventory: z
          .string()
          .optional()
          .describe(
            "Optional path to servers.json. Defaults to FLEETLOOM_INVENTORY or the Go CLI default (~/.config/fleetloom/servers.json).",
          ),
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
        const cfg = {
          ...config,
          inventory: resolveInventory(config.inventory, args.inventory),
        };
        const payload = await adviseDeploy(
          cfg,
          {
            name: args.name?.trim() || undefined,
            tags: args.tags,
            requiredTags: args.requiredTags,
            forbiddenTags: args.forbiddenTags,
            antiAffinityServices: args.antiAffinityServices,
            minMemoryFreeMb: args.minMemoryFreeMb,
            minDiskFreeGb: args.minDiskFreeGb,
            maxLoadPerCore: args.maxLoadPerCore,
            minCpuCores: args.minCpuCores,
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
        "Deep-dive one host: mounts, swap, memory PSI, containers by Compose project, expected-service drift, usable headroom, and constraints. Optional teach=true adds teachNotes for observed host signals.",
      inputSchema: {
        serverId: z.string().min(1).describe("Inventory server id"),
        inventory: z.string().optional(),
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
        "Locate services across hosts by container name, image, Compose project, expected service, or published port.",
      inputSchema: {
        query: z.string().min(1).describe("Search query (name fragment or port number)"),
        inventory: z.string().optional(),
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
        "Side-by-side comparison of two or more hosts: capacity, headroom, tags, and active stacks.",
      inputSchema: {
        serverIds: z
          .array(z.string().min(1))
          .min(2)
          .describe("Two or more inventory server ids"),
        inventory: z.string().optional(),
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
Do not reboot or restart anything. Do not treat swap occupancy or capacity pressure as maintenance.`,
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

Infer a structured WorkloadRequest (name, tags, requiredTags/forbiddenTags, antiAffinityServices, minMemoryFreeMb, minDiskFreeGb, stateful, requiredPorts, needsGpu as needed).
Then call place_service with those fields. Optional: composePath or preset when appropriate.
After placement, call advise_deploy with the same workload (and recommended serverId) for networking/stack/memory checklist.
Never invent recommendedServerId or host proxy topology — Fleetloom decides.`,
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

  // SDK registerTool drops icons from tools/list; patch until upstream forwards them.
  patchToolsListIcons(server, icons);

  const transport = new StdioServerTransport();
  await server.connect(transport);
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
