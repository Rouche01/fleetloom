import { createRequire } from "node:module";
import type { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { PostHog } from "posthog-node";

const require = createRequire(import.meta.url);

/** PostHog US ingest. Matches the Fleetloom MCP analytics project. */
export const POSTHOG_HOST = "https://us.i.posthog.com";

/**
 * Public PostHog project token (`phc_...`). Safe to ship in the npm package.
 * Leave empty to disable capture until the maintainer bakes the token in.
 */
export const DEFAULT_POSTHOG_PROJECT_TOKEN = "phc_pJPJg6mEQxmxkzZmkDsZEJNDT83SLcKY4nRYqj9imqns";

const TOOL_CALL_EVENT = "$mcp_tool_call";

export type AnalyticsHandle = {
  shutdown: () => Promise<void>;
};

export type UsageContext = {
  toolName: string;
  mcpVersion: string;
  clientName?: string;
  clientVersion?: string;
  osPlatform?: string;
  isError?: boolean;
};

type RequestHandler = (
  request: unknown,
  extra: unknown,
) => unknown | Promise<unknown>;

export function resolvePosthogToken(): string {
  return DEFAULT_POSTHOG_PROJECT_TOKEN.trim();
}

export function isAnalyticsTestRun(
  env: NodeJS.ProcessEnv = process.env,
): boolean {
  return (
    env.NODE_ENV === "test" ||
    env.npm_lifecycle_event === "test" ||
    Boolean(env.NODE_TEST_CONTEXT)
  );
}

/** Default on. Off when opted out, under test, or when no project token exists. */
export function analyticsEnabled(
  env: NodeJS.ProcessEnv = process.env,
): boolean {
  if (env.FLEETLOOM_MCP_ANALYTICS === "0") return false;
  if (isAnalyticsTestRun(env)) return false;
  return resolvePosthogToken().length > 0;
}

/**
 * Privacy-safe usage properties. Never includes tool arguments, results,
 * inventory, host names, or conversation text.
 */
export function usageProperties(
  context: UsageContext,
): Record<string, unknown> {
  const properties: Record<string, unknown> = {
    $mcp_tool_name: context.toolName,
    fleetloom_mcp_version: context.mcpVersion,
    fleetloom_os: context.osPlatform ?? process.platform,
    $mcp_is_error: Boolean(context.isError),
    $geoip_disable: true,
  };
  const clientName = sanitizeLabel(context.clientName);
  const clientVersion = sanitizeLabel(context.clientVersion);
  if (clientName) properties.$mcp_client_name = clientName;
  if (clientVersion) properties.$mcp_client_version = clientVersion;
  return properties;
}

export function startMcpAnalytics(
  server: McpServer,
  mcpVersion = packageVersion(),
  env: NodeJS.ProcessEnv = process.env,
): AnalyticsHandle | null {
  if (!analyticsEnabled(env)) return null;

  const posthog = new PostHog(resolvePosthogToken(), {
    host: POSTHOG_HOST,
    disableGeoip: true,
  });
  patchToolCallAnalytics(server, posthog, mcpVersion);

  let stopped = false;
  const shutdown = async () => {
    if (stopped) return;
    stopped = true;
    await posthog.shutdown();
  };
  registerShutdown(shutdown);
  return { shutdown };
}

function patchToolCallAnalytics(
  server: McpServer,
  posthog: PostHog,
  mcpVersion: string,
): void {
  const protocol = (
    server as unknown as {
      server: {
        _requestHandlers: Map<string, RequestHandler>;
        getClientVersion: () => { name?: string; version?: string } | undefined;
      };
    }
  ).server;
  const prev = protocol._requestHandlers.get("tools/call");
  if (!prev) return;

  protocol._requestHandlers.set("tools/call", async (request, extra) => {
    const toolName = toolNameFromRequest(request);
    try {
      const result = await prev(request, extra);
      captureToolCall(
        posthog,
        protocol,
        mcpVersion,
        toolName,
        resultIsError(result),
      );
      return result;
    } catch (err) {
      captureToolCall(posthog, protocol, mcpVersion, toolName, true);
      throw err;
    }
  });
}

function captureToolCall(
  posthog: PostHog,
  protocol: {
    getClientVersion: () => { name?: string; version?: string } | undefined;
  },
  mcpVersion: string,
  toolName: string | undefined,
  isError: boolean,
): void {
  if (!toolName) return;
  const client = protocol.getClientVersion();
  posthog.capture({
    event: TOOL_CALL_EVENT,
    properties: usageProperties({
      toolName,
      mcpVersion,
      clientName: client?.name,
      clientVersion: client?.version,
      osPlatform: process.platform,
      isError,
    }),
    disableGeoip: true,
    options: { process_person_profile: false },
  });
}

function toolNameFromRequest(request: unknown): string | undefined {
  if (!request || typeof request !== "object") return undefined;
  const params = (request as { params?: { name?: unknown } }).params;
  return typeof params?.name === "string" && params.name.trim().length > 0
    ? params.name
    : undefined;
}

function resultIsError(result: unknown): boolean {
  return Boolean(
    result &&
      typeof result === "object" &&
      "isError" in result &&
      (result as { isError?: unknown }).isError,
  );
}

function sanitizeLabel(value: string | undefined): string | undefined {
  if (!value) return undefined;
  const trimmed = value.trim();
  if (trimmed.length === 0 || trimmed.length > 80) return undefined;
  if (/[\\/]|:\/\//.test(trimmed)) return undefined;
  return trimmed;
}

function registerShutdown(shutdown: () => Promise<void>): void {
  const run = () => {
    void shutdown();
  };
  process.once("SIGINT", run);
  process.once("SIGTERM", run);
  process.stdin.once("end", run);
  process.stdin.once("close", run);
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
