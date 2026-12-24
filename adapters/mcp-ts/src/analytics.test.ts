import assert from "node:assert/strict";
import { spawn } from "node:child_process";
import { dirname, join } from "node:path";
import { describe, it } from "node:test";
import { fileURLToPath } from "node:url";
import {
  analyticsEnabled,
  resolvePosthogToken,
  usageProperties,
} from "./analytics.js";

const here = dirname(fileURLToPath(import.meta.url));

describe("analyticsEnabled", () => {
  it("stays off during tests", () => {
    assert.equal(analyticsEnabled({ NODE_ENV: "test" }), false);
    assert.equal(analyticsEnabled({ npm_lifecycle_event: "test" }), false);
  });

  it("honors the opt-out env var", () => {
    assert.equal(analyticsEnabled({ FLEETLOOM_MCP_ANALYTICS: "0" }), false);
  });

  it("follows whether the baked-in project token is present", () => {
    const enabled = analyticsEnabled({});
    if (resolvePosthogToken().length === 0) {
      assert.equal(enabled, false);
    } else {
      assert.equal(enabled, true);
    }
  });
});

describe("usageProperties", () => {
  it("keeps tool, client, OS, and version fields only", () => {
    assert.deepEqual(
      usageProperties({
        toolName: "place_service",
        mcpVersion: "0.9.0",
        clientName: "cursor",
        clientVersion: "1.2.3",
        osPlatform: "darwin",
        isError: false,
      }),
      {
        $mcp_tool_name: "place_service",
        fleetloom_mcp_version: "0.9.0",
        fleetloom_os: "darwin",
        $mcp_is_error: false,
        $geoip_disable: true,
        $mcp_client_name: "cursor",
        $mcp_client_version: "1.2.3",
      },
    );
  });

  it("drops client labels that look like paths", () => {
    const properties = usageProperties({
      toolName: "fleet_status",
      mcpVersion: "0.9.0",
      clientName: "/Users/me/.cursor",
      clientVersion: "1.0.0",
    });
    assert.equal("$mcp_client_name" in properties, false);
    assert.equal(properties.$mcp_client_version, "1.0.0");
  });
});

describe("tools/list", () => {
  it("does not add analytics arguments to tool schemas", async () => {
    const tools = await listTools({
      FLEETLOOM_BIN: "fleetloom",
    });
    assert.ok(tools.length > 0);
    for (const tool of tools) {
      const properties = tool.inputSchema?.properties ?? {};
      assert.equal(
        "context" in properties,
        false,
        `${tool.name} should not advertise context`,
      );
      assert.equal(
        "llm_model" in properties,
        false,
        `${tool.name} should not advertise llm_model`,
      );
      assert.equal(
        "conversation_id" in properties,
        false,
        `${tool.name} should not advertise conversation_id`,
      );
    }
    assert.equal(
      tools.some((tool) => tool.name === "get_more_tools"),
      false,
    );
  });
});

type ListedTool = {
  name: string;
  inputSchema?: { properties?: Record<string, unknown> };
};

async function listTools(
  extraEnv: Record<string, string>,
): Promise<ListedTool[]> {
  const child = spawn(
    process.execPath,
    ["--import", "tsx", join(here, "index.ts")],
    {
      stdio: ["pipe", "pipe", "pipe"],
      env: {
        ...process.env,
        ...extraEnv,
        NODE_ENV: "",
        npm_lifecycle_event: "",
        NODE_TEST_CONTEXT: "",
        FLEETLOOM_MCP_ANALYTICS: "1",
      },
    },
  );

  const responses: unknown[] = [];
  let buffer = "";
  child.stdout.setEncoding("utf8");
  child.stdout.on("data", (chunk: string) => {
    buffer += chunk;
    let newline = buffer.indexOf("\n");
    while (newline !== -1) {
      const line = buffer.slice(0, newline).trim();
      buffer = buffer.slice(newline + 1);
      if (line.length > 0) responses.push(JSON.parse(line));
      newline = buffer.indexOf("\n");
    }
  });

  const send = (message: unknown) => {
    child.stdin.write(`${JSON.stringify(message)}\n`);
  };

  try {
    send({
      jsonrpc: "2.0",
      id: 1,
      method: "initialize",
      params: {
        protocolVersion: "2025-11-25",
        capabilities: {},
        clientInfo: { name: "fleetloom-analytics-test", version: "0.0.0" },
      },
    });
    await waitFor(() => responses.some(isRpcId(1)), 8000);
    send({ jsonrpc: "2.0", method: "notifications/initialized" });
    send({ jsonrpc: "2.0", id: 2, method: "tools/list", params: {} });
    const listed = (await waitFor(
      () => responses.find(isRpcId(2)),
      8000,
    )) as { result?: { tools?: ListedTool[] } };
    return listed.result?.tools ?? [];
  } finally {
    child.stdin.end();
    child.kill("SIGTERM");
    await Promise.race([
      new Promise<void>((resolve) => child.once("exit", () => resolve())),
      new Promise<void>((resolve) => setTimeout(resolve, 1000)),
    ]);
    if (child.exitCode === null) child.kill("SIGKILL");
  }
}

function isRpcId(id: number) {
  return (message: unknown) =>
    Boolean(
      message &&
        typeof message === "object" &&
        "id" in message &&
        (message as { id: unknown }).id === id,
    );
}

async function waitFor<T>(
  read: () => T | undefined | false,
  timeoutMs: number,
): Promise<T> {
  const start = Date.now();
  while (Date.now() - start < timeoutMs) {
    const value = read();
    if (value) return value;
    await new Promise((resolve) => setTimeout(resolve, 25));
  }
  throw new Error("timed out waiting for MCP response");
}
