#!/usr/bin/env node
import { createRequire } from "node:module";
import { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { StdioServerTransport } from "@modelcontextprotocol/sdk/server/stdio.js";
import { z } from "zod";
import { expandUserPath, loadConfig, placeService, runFleetloom } from "./cli.js";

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
] as const;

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
        "Recommend where to deploy a workload on the fleet. The model must infer structured infra requirements from the project/chat (name, tags, RAM/disk, stateful) and pass them here. Fleetloom scores live host facts and returns a ranked recommendation; do not invent the host yourself.",
      inputSchema: {
        name: z
          .string()
          .min(1)
          .describe("Workload / service name, e.g. nextcloud or batch-worker"),
        tags: z
          .array(z.enum(TAGS))
          .optional()
          .describe(
            "Placement affinity tags inferred from the workload, e.g. storage-heavy, memory-heavy, public-apps",
          ),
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
        stateful: z
          .boolean()
          .optional()
          .describe("True for databases / persistent data apps that prefer RAM headroom"),
        notes: z
          .string()
          .optional()
          .describe("Short rationale for the inferred requirements"),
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
        const cfg = {
          ...config,
          inventory: resolveInventory(config.inventory, args.inventory),
        };
        const payload = await placeService(cfg, {
          name: args.name,
          tags: args.tags,
          minMemoryFreeMb: args.minMemoryFreeMb,
          minDiskFreeGb: args.minDiskFreeGb,
          maxLoadPerCore: args.maxLoadPerCore,
          stateful: args.stateful,
          notes: args.notes,
        });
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
