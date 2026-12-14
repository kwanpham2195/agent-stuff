// Draw a Mermaid file as an SVG that rsvg-convert can rasterize.
// Usage: node mermaid-png.mjs <pele.js> <input.mmd> <output.svg>
//
// Pele colors every shape with CSS custom properties (var(--pele-*)), which rsvg-convert ignores,
// so shapes come out black. Replace each var() and color-mix() in presentation/style attributes.
import { readFileSync, writeFileSync } from "node:fs";
import { pathToFileURL } from "node:url";

const [pelePath, input, output] = process.argv.slice(2);
const { render, PeleError } = await import(pathToFileURL(pelePath).href);

// Pele's defaults reject large charts; these are sized for large diagrams.
const options = { fontSize: 16, limit: 1_000_000, outputLimit: 8_000_000, maxEdges: 10_000 };
// Hues close to references/palette.md; each keeps white chart labels at >= 4.5:1 contrast.
const palette = {
  "--pele-accent": "#3d6fa6", "--pele-critical": "#b4473f",
  "--pele-series-1": "#3d6fa6", "--pele-series-2": "#a8661b", "--pele-series-3": "#2f7d4f",
  "--pele-series-4": "#b4473f", "--pele-series-5": "#7a52a8", "--pele-series-6": "#2a7a85",
  "--pele-series-7": "#a64d79", "--pele-series-8": "#6b7280",
};
// Light theme for PNG output; SVG-declared chart themeVariables override these defaults.
const theme = {
  ...palette,
  "--pele-font": "Helvetica, Arial, sans-serif", "--pele-font-mono": "Menlo, monospace",
  "--pele-bg": "#ffffff", "--pele-fg": "#1f2937", "--pele-muted": "#5f6b7a", "--pele-line": "#5b6779",
  "--pele-fg-on-light": "#1f1f1f", "--pele-fg-on-dark": "#ffffff",
  "--pele-surface": "#f5f7fa", "--pele-surface-alt": "#fafbfd", "--pele-border": "#b4c2d6",
};

const splitTopLevel = (str, sep) => {
  const parts = [];
  let depth = 0, start = 0;
  for (let i = 0; i < str.length; i++) {
    const ch = str[i];
    if (ch === "(") depth++;
    else if (ch === ")" && depth > 0) depth--;
    else if (ch === sep && depth === 0) {
      parts.push(str.slice(start, i));
      start = i + 1;
    }
  }
  parts.push(str.slice(start));
  return parts;
};

const replaceCall = (str, fnName, handler) => {
  const lower = str.toLowerCase();
  const needle = `${fnName.toLowerCase()}(`;
  let out = "", pos = 0;
  while (pos < str.length) {
    const idx = lower.indexOf(needle, pos);
    if (idx === -1) return out + str.slice(pos);
    if (idx > 0 && /[\w-]/.test(str[idx - 1])) {
      out += str.slice(pos, idx + needle.length);
      pos = idx + needle.length;
      continue;
    }
    let depth = 1, end = idx + needle.length;
    while (end < str.length && depth > 0) {
      if (str[end] === "(") depth++;
      else if (str[end] === ")") depth--;
      end++;
    }
    if (depth !== 0) return out + str.slice(pos);
    out += str.slice(pos, idx) + handler(str.slice(idx, end), str.slice(idx + needle.length, end - 1));
    pos = end;
  }
  return out;
};

// Resolve simple CSS Color 5 color-mix(in srgb, ...) calls (e.g., Pele cluster title halos and
// light chart series overrides) because rsvg-convert drops them and Pele checks hex contrast.
const parseRgb = (raw) => {
  const t = raw.trim().toLowerCase();
  if (t === "white") return [255, 255, 255];
  if (t === "black") return [0, 0, 0];
  let m = t.match(/^#([0-9a-f]{3})$/);
  if (m) return [...m[1]].map((c) => parseInt(c + c, 16));
  m = t.match(/^#([0-9a-f]{6})$/);
  if (m) return [0, 2, 4].map((i) => parseInt(m[1].slice(i, i + 2), 16));
  m = t.match(/^rgb\(\s*(\d+(?:\.\d+)?)\s*,\s*(\d+(?:\.\d+)?)\s*,\s*(\d+(?:\.\d+)?)\s*\)$/)
    ?? t.match(/^rgb\(\s*(\d+(?:\.\d+)?)\s+(\d+(?:\.\d+)?)\s+(\d+(?:\.\d+)?)\s*\)$/);
  if (m) return m.slice(1, 4).map((v) => Math.min(255, Math.max(0, Math.round(Number(v)))));
  return null;
};

const parseMixPart = (part) => {
  const t = part.trim();
  let m = t.match(/^(.+?)\s+(\d+(?:\.\d+)?)%$/);
  if (m) return { rgb: parseRgb(m[1]), pct: Number(m[2]) };
  m = t.match(/^(\d+(?:\.\d+)?)%\s+(.+)$/);
  if (m) return { rgb: parseRgb(m[2]), pct: Number(m[1]) };
  return { rgb: parseRgb(t), pct: null };
};

const resolveColorMix = (s) =>
  replaceCall(s, "color-mix", (match, rawInner) => {
    const parts = splitTopLevel(resolveColorMix(rawInner), ",");
    if (parts.length !== 3 || !/^\s*in\s+srgb\s*$/i.test(parts[0])) return match;
    const a = parseMixPart(parts[1]);
    const b = parseMixPart(parts[2]);
    if (!a.rgb || !b.rgb) return match;
    const p1 = a.pct ?? (b.pct === null ? 50 : 100 - b.pct);
    const p2 = b.pct ?? (a.pct === null ? 50 : 100 - a.pct);
    const sum = p1 + p2;
    if (p1 < 0 || p2 < 0 || p1 > 100 || p2 > 100) return match;
    if (sum === 0) {
      const ch = a.rgb.map((v, i) => Math.round((v + b.rgb[i]) / 2));
      return `rgba(${ch[0]},${ch[1]},${ch[2]},0)`;
    }
    const w1 = p1 / sum;
    const w2 = p2 / sum;
    const ch = a.rgb.map((v, i) => Math.round(v * w1 + b.rgb[i] * w2));
    if (sum < 100) return `rgba(${ch[0]},${ch[1]},${ch[2]},${Number((sum / 100).toFixed(4))})`;
    return `#${ch.map((v) => v.toString(16).padStart(2, "0")).join("")}`;
  });

// Resolve color-mix() in chart series themeVariables by appending a trailing Pele init
// directive built from Pele's own parsed --pele-series-1..8 tokens, so Pele picks
// --pele-fg-on-light without rewriting user YAML frontmatter, titles, or directives.
const seriesConfig = {
  pie: { prefix: "pie", first: 1 },
  gitGraph: { prefix: "git", first: 0 },
  timeline: { prefix: "cScale", first: 0 },
  radar: { prefix: "cScale", first: 0 },
  treemap: { prefix: "cScale", first: 0 },
  mindmap: { prefix: "cScale", first: 1 },
  venn: { prefix: "venn", first: 1, repeat: true },
};

const getRootProps = (markup) => {
  const rootStyle = markup.match(/<svg\b[^>]*>/)?.[0].match(/\bstyle="([^"]*)"/)?.[1] ?? "";
  const map = {};
  for (const decl of splitTopLevel(rootStyle, ";")) {
    const colon = decl.indexOf(":");
    if (colon === -1) continue;
    const name = decl.slice(0, colon).trim();
    if (/^--[\w-]+$/.test(name)) map[name] = decl.slice(colon + 1).trim();
  }
  return map;
};

const buildResolvedSeriesInit = (type, rootSeries) => {
  const resolved = Array(8).fill(undefined);
  let changed = false;
  for (let i = 0; i < 8; i++) {
    const raw = rootSeries[`--pele-series-${i + 1}`];
    if (raw === undefined) continue;
    const next = resolveColorMix(raw);
    if (next !== raw) changed = true;
    resolved[i] = next;
  }
  if (!changed) return null;
  if (type === "xychart") {
    const plotColorPalette = resolved.map((v) => v ?? "").join(",");
    return `%%{init: ${JSON.stringify({ themeVariables: { xyChart: { plotColorPalette } } })}}%%`;
  }
  const spec = seriesConfig[type];
  if (!spec) return null;
  const tv = {};
  for (let i = 0; i < 8; i++) {
    const raw = rootSeries[`--pele-series-${i + 1}`];
    if (spec.repeat) tv[`${spec.prefix}${spec.first + i}`] = resolved[i] ?? " ";
    else if (resolved[i] !== undefined && resolved[i] !== raw) {
      tv[`${spec.prefix}${spec.first + i}`] = resolved[i];
    }
  }
  return `%%{init: ${JSON.stringify({ themeVariables: tv })}}%%`;
};

const source = readFileSync(input, "utf8");
let type, svg;
try {
  ({ type, svg } = render(source, options));
} catch (e) {
  if (!(e instanceof PeleError)) throw e;
  console.error(`mermaid-png: ${input}: ${e.message}`);
  process.exit(1);
}

const initOverride = buildResolvedSeriesInit(type, getRootProps(svg));
if (initOverride) {
  const patched = `${source}\n${initOverride}\n`;
  ({ svg } = render(patched, { ...options, limit: Math.max(options.limit, patched.length) }));
}

// An .html output maps Pele's surface tokens to chat theme variables while keeping --pele-bg
// opaque for cards/masks and pairing palette fills with white chart labels across light and dark.
if (output.endsWith(".html")) {
  const map = {
    ...palette,
    "--pele-bg": "var(--background, #fff)", "--pele-fg": "var(--foreground)",
    "--pele-muted": "var(--muted-foreground)", "--pele-line": "var(--foreground)",
    "--pele-surface": "var(--card)", "--pele-surface-alt": "var(--secondary)",
    "--pele-border": "var(--border)", "--pele-radius": "6px",
    "--pele-font": "var(--font-sans)", "--pele-font-mono": "var(--font-mono)",
  };
  const vars = Object.entries(map).map(([k, v]) => `${k}:${v}`).join(";");
  const css = `.diagram{${vars}}.diagram svg{display:block;width:100%;height:auto}.diagram .pele-slice-labels,.diagram .pele-leaves{fill:#fff}.diagram .pele-branch>text[fill="var(--_bg)"],.diagram .pele-task>text[fill="var(--_bg)"],.diagram .pele-timeline text[fill="var(--_bg)"]{fill:#fff}`;
  writeFileSync(output, `<!doctype html><html><head><meta charset="utf-8"><style>${css}</style></head><body><div class="diagram">${svg}</div></body></html>\n`);
  process.exit(0);
}

const props = { ...theme, ...getRootProps(svg) };
const resolveVar = (s) =>
  replaceCall(s, "var", (match, inner) => {
    const parts = splitTopLevel(inner, ",");
    const name = parts[0].trim();
    if (!/^--[\w-]+$/.test(name)) return match;
    if (name in props) return props[name];
    return parts.length > 1 ? parts.slice(1).join(",").trim() : match;
  });

const resolve = (s) => {
  for (let i = 0, prev; i < 16 && prev !== s; i++) {
    prev = s;
    s = resolveColorMix(resolveVar(s));
  }
  return s;
};
for (const name of Object.keys(props)) props[name] = resolve(props[name]);

// Scope variable substitution and unresolved-color checks to SVG presentation/style attributes
// so literal diagram text such as "color-mix(...)" is never altered.
const paintAttr = /(\s(?:style|fill|stroke|color|stop-color|flood-color|lighting-color|font-family|font-weight)\s*=\s*")([^"]*)(")/gi;
let leftover = null;
svg = svg.replace(/<[a-zA-Z][\w:-]*(?:\s[^<>]*)?>/g, (tag) =>
  tag.replace(paintAttr, (_, pre, val, post) => {
    const resolved = resolve(val);
    if (!leftover) {
      const m = resolved.match(/(?:^|[^\w-])((?:var|color-mix)\()/i);
      if (m) leftover = m[1];
    }
    return `${pre}${resolved}${post}`;
  })
);
if (!leftover) leftover = svg.match(/<style\b/i)?.[0] ?? null;
if (leftover) console.error(`mermaid-png: ${input}: SVG still uses ${leftover}; check the PNG for black shapes`);
writeFileSync(output, svg);
