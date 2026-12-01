import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import type { Icon } from "@modelcontextprotocol/sdk/types.js";

const here = dirname(fileURLToPath(import.meta.url));

function dataUriIcon(
  filename: string,
  opts: { mimeType?: string; theme?: "light" | "dark" } = {},
): Icon | undefined {
  const candidates = [
    join(here, "..", "assets", filename),
    join(here, "assets", filename),
  ];
  for (const path of candidates) {
    try {
      const buf = readFileSync(path);
      // Omit `sizes` — some Cursor MCP client builds rejected array sizes.
      return {
        src: `data:image/png;base64,${buf.toString("base64")}`,
        mimeType: opts.mimeType ?? "image/png",
        ...(opts.theme ? { theme: opts.theme } : {}),
      };
    } catch {
      // try next path
    }
  }
  return undefined;
}

const SITE_ICON_48 = "https://fleetloom.theemate.com/assets/favicon-48.png";
const SITE_ICON_192 = "https://fleetloom.theemate.com/assets/icon.png";

/** Fleetloom brand icons for MCP serverInfo (and optional tool metadata). */
export function fleetloomIcons(): Icon[] {
  const icons: Icon[] = [];
  // Prefer embedded PNGs so npx/offline installs still advertise a logo.
  const compact = dataUriIcon("icon-48.png");
  const large = dataUriIcon("icon-192.png");
  const dark = dataUriIcon("icon-48-dark.png", { theme: "dark" });
  if (compact) icons.push(compact);
  if (large) icons.push(large);
  if (dark) icons.push(dark);
  // HTTPS fallbacks for clients that prefer fetchable URLs.
  icons.push(
    { src: SITE_ICON_48, mimeType: "image/png" },
    { src: SITE_ICON_192, mimeType: "image/png" },
  );
  return icons;
}
