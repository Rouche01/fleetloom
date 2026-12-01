#!/usr/bin/env node
import { createRequire } from "node:module";
import { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { StdioServerTransport } from "@modelcontextprotocol/sdk/server/stdio.js";
import { z } from "zod";
import {
  expandUserPath,
  loadConfig,
  placeService,
  placeWorkloads,
  runFleetloom,
} from "./cli.js";

const require = createRequire(import.meta.url);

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
    .describe("Path to docker-compose.yml / compose.yaml to infer requirements"),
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

async function main() {
  const config = loadConfig();
  const server = new McpServer({
    name: "fleetloom",
    version: packageVersion(),
  });

  server.registerTool(
    "fleet_status",
    {
      description:
        "Poll the Tailscale/SSH fleet and return a plain-English health summary plus structured host facts. Use when the user asks how the fleet looks, which hosts are under pressure, or for live capacity.",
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
        const payload = await runFleetloom(cfg, ["status"]);
        return textResult(payload);
      } catch (err) {
        return errorResult(err);
      }
    },
  );

  server.registerTool(
    "list_servers",
    {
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
    "place_service",
    {
      description:
        "Recommend where to deploy a workload on the fleet. Infer structured infra requirements (or pass composePath/preset). Fleetloom scores live host facts and returns a ranked recommendation with optional scoreBreakdown; do not invent the host yourself.",
      inputSchema: {
        ...workloadFields,
        inventory: z
          .string()
          .optional()
          .describe(
            "Optional path to servers.json. Defaults to FLEETLOOM_INVENTORY or the Go CLI default (~/.config/fleetloom/servers.json).",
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

  const transport = new StdioServerTransport();
  await server.connect(transport);
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
