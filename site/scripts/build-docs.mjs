#!/usr/bin/env node
/**
 * Sync repo docs/*.md → site/public/docs/*.html (canonical source stays in /docs).
 */
import { mkdir, readdir, readFile, rm, writeFile } from "node:fs/promises";
import path from "node:path";
import { fileURLToPath } from "node:url";
import MarkdownIt from "markdown-it";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const siteRoot = path.resolve(__dirname, "..");
const repoRoot = path.resolve(siteRoot, "..");
const docsSrc = path.join(repoRoot, "docs");
const docsOut = path.join(siteRoot, "public", "docs");
const githubBlob = "https://github.com/Rouche01/fleetloom/blob/main";
const siteOrigin = "https://fleetloom.theemate.com";
const ogImage = `${siteOrigin}/assets/og-image.jpg`;

/** @type {{ slug: string; file: string; title: string; blurb: string }[]} */
const DOC_ORDER = [
  {
    slug: "how-it-works",
    file: "how-it-works.md",
    title: "How it works",
    blurb: "Inventory → poll → place — the mental model in a few screens.",
  },
  {
    slug: "learn",
    file: "learn.md",
    title: "Learn",
    blurb: "Add --teach to get plain-English notes on the concepts in your output.",
  },
  {
    slug: "install",
    file: "install.md",
    title: "Install",
    blurb: "Homebrew, release binaries, go install, and first-run.",
  },
  {
    slug: "inventory",
    file: "inventory.md",
    title: "Inventory",
    blurb: "servers.json fields, tags, constraints, and degraded collection.",
  },
  {
    slug: "mcp",
    file: "mcp.md",
    title: "MCP",
    blurb: "Cursor, Claude, VS Code, Windsurf setup and tool reference.",
  },
  {
    slug: "safety",
    file: "safety.md",
    title: "Safety",
    blurb: "What Fleetloom runs over SSH — read-only probes only.",
  },
  {
    slug: "telemetry",
    file: "telemetry.md",
    title: "Telemetry",
    blurb: "Optional Beszel Hub login and historical load/memory enrichment.",
  },
  {
    slug: "diagnose",
    file: "diagnose.md",
    title: "Diagnose",
    blurb: "On-demand redacted log findings for one host — OOM, disk, restart loops, and more.",
  },
  {
    slug: "data-model",
    file: "data-model.md",
    title: "Data model",
    blurb: "Shared vocabulary for hosts, workloads, drift, and headroom.",
  },
];

function rewriteHref(href) {
  if (
    !href ||
    href.startsWith("http://") ||
    href.startsWith("https://") ||
    href.startsWith("//") ||
    href.startsWith("#") ||
    href.startsWith("mailto:") ||
    href.startsWith("cursor:")
  ) {
    return href;
  }

  const mdMatch = href.match(/^(?:\.\.?\/)?([A-Za-z0-9_-]+)\.md(#.*)?$/);
  if (mdMatch) {
    return `/docs/${mdMatch[1]}/${mdMatch[2] || ""}`;
  }

  if (href.startsWith("../schemas/")) {
    return href.replace("../schemas/", "/schemas/");
  }

  if (href.startsWith("../")) {
    return `${githubBlob}/${href.slice(3)}`;
  }

  return href;
}

/** GitHub-style heading slug so in-repo #anchors work on the site too. */
function slugify(text) {
  return text
    .toLowerCase()
    .trim()
    .replace(/[^\p{L}\p{N}\s-]/gu, "")
    .replace(/\s/g, "-");
}

function createMarkdown() {
  const md = new MarkdownIt({
    html: false,
    linkify: true,
    typographer: true,
  });

  md.core.ruler.push("heading_ids", (state) => {
    const used = new Map();
    const tokens = state.tokens;
    for (let i = 0; i < tokens.length; i++) {
      if (tokens[i].type !== "heading_open") continue;
      const inline = tokens[i + 1];
      if (!inline || inline.type !== "inline") continue;
      const base = slugify(inline.content) || "section";
      const n = used.get(base) ?? 0;
      used.set(base, n + 1);
      tokens[i].attrSet("id", n === 0 ? base : `${base}-${n}`);
    }
  });

  const defaultLinkOpen =
    md.renderer.rules.link_open ||
    ((tokens, idx, options, _env, self) => self.renderToken(tokens, idx, options));

  md.renderer.rules.link_open = (tokens, idx, options, env, self) => {
    const token = tokens[idx];
    const hrefIdx = token.attrIndex("href");
    if (hrefIdx >= 0) {
      token.attrs[hrefIdx][1] = rewriteHref(token.attrs[hrefIdx][1]);
    }
    const href = hrefIdx >= 0 ? token.attrs[hrefIdx][1] : "";
    if (/^https?:\/\//.test(href) && !href.includes("fleetloom.theemate.com")) {
      token.attrSet("rel", "noopener noreferrer");
      token.attrSet("target", "_blank");
    }
    return defaultLinkOpen(tokens, idx, options, env, self);
  };

  return md;
}

function escapeHtml(s) {
  return s
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
}

function pageShell({ title, description, activeSlug, body, editPath, path: pagePath }) {
  const nav = DOC_ORDER.map((d) => {
    const current = d.slug === activeSlug ? ' aria-current="page"' : "";
    return `<a href="/docs/${d.slug}/"${current}>${escapeHtml(d.title)}</a>`;
  }).join("\n            ");

  const edit = editPath
    ? `<p class="docs-edit"><a href="${githubBlob}/${editPath}">Edit on GitHub</a></p>`
    : "";

  const canonical = `${siteOrigin}${pagePath}`;
  const fullTitle = `${title} · Fleetloom`;

  return `<!DOCTYPE html>
<html lang="en">
  <head>
    <meta charset="utf-8" />
    <meta name="viewport" content="width=device-width, initial-scale=1" />
    <title>${escapeHtml(fullTitle)}</title>
    <meta name="description" content="${escapeHtml(description)}" />
    <meta name="theme-color" content="#F3F7F6" />
    <link rel="canonical" href="${escapeHtml(canonical)}" />
    <meta property="og:type" content="website" />
    <meta property="og:site_name" content="Fleetloom" />
    <meta property="og:url" content="${escapeHtml(canonical)}" />
    <meta property="og:title" content="${escapeHtml(fullTitle)}" />
    <meta property="og:description" content="${escapeHtml(description)}" />
    <meta property="og:image" content="${escapeHtml(ogImage)}" />
    <meta property="og:image:width" content="1200" />
    <meta property="og:image:height" content="630" />
    <meta name="twitter:card" content="summary_large_image" />
    <meta name="twitter:title" content="${escapeHtml(fullTitle)}" />
    <meta name="twitter:description" content="${escapeHtml(description)}" />
    <meta name="twitter:image" content="${escapeHtml(ogImage)}" />
    <link rel="icon" href="/assets/favicon.png" type="image/png" />
    <link rel="icon" href="/assets/favicon-32.png" type="image/png" sizes="32x32" />
    <link rel="apple-touch-icon" href="/assets/favicon-48.png" />
    <link rel="preconnect" href="https://fonts.googleapis.com" />
    <link rel="preconnect" href="https://fonts.gstatic.com" crossorigin />
    <link
      href="https://fonts.googleapis.com/css2?family=Manrope:wght@400;500;600;700&family=IBM+Plex+Mono:wght@400;500&display=swap"
      rel="stylesheet"
    />
    <link rel="stylesheet" href="/styles.css" />
  </head>
  <body class="docs-page">
    <header class="site-header">
      <div class="shell site-header__inner">
        <a href="/">
          <img
            class="logo-lockup"
            src="/assets/logo.png"
            alt="Fleetloom"
            width="128"
            height="32"
            decoding="async"
          />
        </a>
        <button
          type="button"
          class="site-nav-toggle"
          aria-expanded="false"
          aria-controls="site-nav"
          aria-label="Open menu"
        >
          <span class="site-nav-toggle__bars" aria-hidden="true"></span>
        </button>
        <nav id="site-nav" class="site-nav" aria-label="Primary">
          <a href="/">Home</a>
          <a href="/docs/"${activeSlug ? "" : ' aria-current="page"'}>Docs</a>
        </nav>
      </div>
    </header>

    <div class="shell docs-layout">
      <aside class="docs-sidebar" aria-label="Documentation">
        <p class="docs-sidebar__label">Docs</p>
        <nav class="docs-side-nav">
            ${nav}
        </nav>
      </aside>
      <main class="docs-main">
        ${body}
        ${edit}
      </main>
    </div>

    <footer class="site-footer">
      <div class="shell site-footer__inner">
        <img
          class="logo-mark"
          src="/assets/icon.png"
          alt=""
          width="32"
          height="32"
          decoding="async"
        />
        <nav class="footer-nav" aria-label="Footer">
          <a href="/docs/">Docs</a>
          <span aria-hidden="true">·</span>
          <a href="https://github.com/Rouche01/fleetloom">GitHub</a>
          <span aria-hidden="true">·</span>
          <a href="https://www.npmjs.com/package/@fleetloom/mcp">npm</a>
          <span aria-hidden="true">·</span>
          <a href="https://github.com/Rouche01/fleetloom/blob/main/LICENSE">MIT license</a>
        </nav>
      </div>
    </footer>
    <script src="/nav.js" defer></script>
    <!-- Cloudflare Web Analytics -->
    <script
      type="module"
      src="https://static.cloudflareinsights.com/beacon.min.js"
      data-cf-beacon='{"token": "24174b95cb09498a866785d609899664"}'
    ></script>
    <!-- End Cloudflare Web Analytics -->
  </body>
</html>
`;
}

async function main() {
  const md = createMarkdown();
  await rm(docsOut, { recursive: true, force: true });
  await mkdir(docsOut, { recursive: true });

  const files = await readdir(docsSrc);
  const byFile = new Map(DOC_ORDER.map((d) => [d.file, d]));

  for (const entry of DOC_ORDER) {
    if (!files.includes(entry.file)) {
      throw new Error(`missing docs/${entry.file}`);
    }
  }

  for (const file of files) {
    if (!file.endsWith(".md")) continue;
    if (!byFile.has(file)) {
      // Maintainer-only docs (e.g. release.md) stay in the repo, not the public site.
      console.warn(`skipping unlisted docs/${file}`);
    }
  }

  const indexCards = DOC_ORDER.map(
    (d) => `          <a class="docs-card" href="/docs/${d.slug}/">
            <h2>${escapeHtml(d.title)}</h2>
            <p>${escapeHtml(d.blurb)}</p>
          </a>`,
  ).join("\n");

  const indexHtml = pageShell({
    title: "Docs",
    description:
      "Fleetloom documentation: how it works, learn mode, install, inventory, MCP, safety, telemetry, and data model.",
    activeSlug: "",
    editPath: "",
    path: "/docs/",
    body: `<header class="docs-index-header">
          <p class="eyebrow">Documentation</p>
          <h1>Fleetloom docs</h1>
          <p class="lede muted">
            Install, learn mode, inventory, MCP setup, safety, and the data model — mirrored from
            the repo on every site deploy.
          </p>
        </header>
        <div class="docs-card-grid">
${indexCards}
        </div>`,
  });
  await writeFile(path.join(docsOut, "index.html"), indexHtml, "utf8");

  for (const entry of DOC_ORDER) {
    const raw = await readFile(path.join(docsSrc, entry.file), "utf8");
    const rendered = md.render(raw);
    const html = pageShell({
      title: entry.title,
      description: entry.blurb,
      activeSlug: entry.slug,
      editPath: `docs/${entry.file}`,
      path: `/docs/${entry.slug}/`,
      body: `<article class="docs-prose">
${rendered}
        </article>`,
    });
    const dir = path.join(docsOut, entry.slug);
    await mkdir(dir, { recursive: true });
    await writeFile(path.join(dir, "index.html"), html, "utf8");
  }

  const sitemapPaths = ["/", "/docs/", ...DOC_ORDER.map((d) => `/docs/${d.slug}/`)];
  const lastmod = new Date().toISOString().slice(0, 10);
  const sitemap = `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
${sitemapPaths
  .map(
    (p) => `  <url>
    <loc>${siteOrigin}${p}</loc>
    <lastmod>${lastmod}</lastmod>
  </url>`,
  )
  .join("\n")}
</urlset>
`;
  await writeFile(path.join(siteRoot, "public", "sitemap.xml"), sitemap, "utf8");

  console.log(`built ${DOC_ORDER.length} docs → public/docs/ (+ sitemap.xml)`);
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
