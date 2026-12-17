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

const parseRgba = (raw) => {
  const m = raw.trim().toLowerCase().match(
    /^rgba\(\s*(\d+(?:\.\d+)?)\s*,\s*(\d+(?:\.\d+)?)\s*,\s*(\d+(?:\.\d+)?)\s*,\s*((?:\d+(?:\.\d+)?|\.\d+))\s*\)$/
  );
  if (!m) return null;
  const a = Number(m[4]);
  if (!Number.isFinite(a) || a < 0 || a > 1) return null;
  const rgb = m.slice(1, 4).map((v) => Math.min(255, Math.max(0, Math.round(Number(v)))));
  return { rgb, a };
};

// Built-in palette classes from references/palette.md so %% legend: works even without classDef
// (for example on sequenceDiagram rect/box blocks).
const builtinPalette = {
  start: { fill: "#eaf1fb", stroke: "#8fb0dc" },
  active: { fill: "#e9f5ee", stroke: "#8cc4a2" },
  pending: { fill: "#fdf5e3", stroke: "#e3c27a" },
  done: { fill: "#2e7d4f", stroke: "#2e7d4f" },
  bad: { fill: "#fbeceb", stroke: "#e3a19b" },
  external: { fill: "#f3eefb", stroke: "#b9a3dc" },
  store: { fill: "#e8f5f6", stroke: "#8cc7cc" },
  legacy: { fill: "#f3f4f5", stroke: "#b8bcc1", dash: "4 3" },
};

const stripFrontmatter = (src) => src.replace(/^---\r?\n[\s\S]*?\r?\n---(?:\r?\n|$)/, "");

const escXml = (s) =>
  s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");

const deriveBorder = (color) => {
  const rgb = parseRgb(color) ?? parseRgba(color)?.rgb;
  if (!rgb) return "var(--pele-border)";
  return resolveColorMix(`color-mix(in srgb, rgb(${rgb.join(",")}) 72%, #1f2937)`);
};

const multilineQuoteTypes = new Set([
  "er", "block", "mindmap", "kanban", "c4", "pie", "gitGraph", "xychart",
  "architecture", "requirement",
]);

const canOpenQuotedString = (stmt, type) => {
  const t = stmt.trim();
  if (/^acc(?:Title|Descr)\b/i.test(t)) return false;
  if (type === "flowchart" || type === "agentflow") return true;
  if (type === "state") return /^state$/i.test(t);
  if (type === "class") return /[(\[{,=]$/.test(t) || /^(?:note|namespace)$/i.test(t);
  if (!multilineQuoteTypes.has(type)) return false;
  if (!t) return true;
  if (/[(\[{|>:,=/\\]$/.test(t)) return true;
  return /^(?:title|section|namespace)$/i.test(t);
};

// Scan Mermaid source outside double-quoted strings (for diagram types that support multiline
// quotes) and %%{...}%% blocks so multiline labels do not trigger legend/classDef parsing and
// semicolon-separated classDef statements resolve.
const scanMermaid = (src, type) => {
  const text = stripFrontmatter(src);
  const comments = [];
  const statements = [];
  let stmt = "";
  let atLineStart = true;
  let inQuote = false;

  const flushStmt = () => {
    const trimmed = stmt.trim();
    if (trimmed) statements.push(trimmed);
    stmt = "";
  };

  for (let i = 0; i < text.length; i++) {
    const ch = text[i];
    if (inQuote) {
      stmt += ch;
      if (ch === '"') inQuote = false;
      continue;
    }
    if (text.startsWith("%%{", i)) {
      const end = text.indexOf("}%%", i + 3);
      if (end === -1) break;
      i = end + 2;
      continue;
    }
    if (atLineStart && text.startsWith("%%", i)) {
      let end = i + 2;
      while (end < text.length && text[end] !== "\n" && text[end] !== "\r") end++;
      comments.push(text.slice(i, end));
      i = end - 1;
      atLineStart = false;
      continue;
    }
    if (ch === "\n" || ch === "\r") {
      flushStmt();
      atLineStart = true;
      continue;
    }
    if (ch === ";") {
      flushStmt();
      atLineStart = false;
      continue;
    }
    if (ch === '"' && canOpenQuotedString(stmt, type) && text.indexOf('"', i + 1) !== -1) {
      inQuote = true;
      stmt += ch;
      atLineStart = false;
      continue;
    }
    stmt += ch;
    if (ch !== " " && ch !== "\t") atLineStart = false;
  }
  flushStmt();
  return { comments, statements };
};

const parseClassDefs = (statements) => {
  const defs = Object.create(null);
  for (const stmt of statements) {
    const m = stmt.match(/^classDef\s+([\w,-]+)\s+(.+?)\s*$/);
    if (!m) continue;
    const style = {};
    for (const part of splitTopLevel(m[2], ",")) {
      const colon = part.indexOf(":");
      if (colon === -1) continue;
      const k = part.slice(0, colon).trim().toLowerCase();
      const v = part.slice(colon + 1).trim().replace(/;+$/, "").trim();
      if (!v) continue;
      if (k === "fill") style.fill = v;
      else if (k === "stroke") style.stroke = v;
      else if (k === "color") style.color = v;
      else if (k === "stroke-dasharray") style.dash = v;
    }
    if (!Object.keys(style).length) continue;
    for (const name of m[1].split(",").map((s) => s.trim()).filter(Boolean)) {
      defs[name] = { ...defs[name], ...style };
    }
  }
  return defs;
};

const parseLegend = (comments, inputName) => {
  const items = [];
  for (const line of comments) {
    const m = line.match(/^%%\s*legend\s*:(.*)$/i);
    if (!m) continue;
    const body = m[1].trim();
    if (!body) {
      console.error(`mermaid-png: ${inputName}: empty legend directive`);
      process.exit(1);
    }
    for (const rawPart of splitTopLevel(body, ",")) {
      const part = rawPart.trim();
      const eq = part.indexOf("=");
      const key = eq === -1 ? "" : part.slice(0, eq).trim();
      const label = eq === -1 ? "" : part.slice(eq + 1).trim();
      if (!key || !label) {
        console.error(`mermaid-png: ${inputName}: invalid legend entry "${part}"`);
        process.exit(1);
      }
      items.push({ key, label });
    }
  }
  return items;
};

const resolveLegendStyle = (key, classDefs, inputName) => {
  if (Object.hasOwn(classDefs, key)) {
    const d = classDefs[key];
    const fill = d.fill ?? (d.stroke ? "none" : d.color) ?? "var(--pele-surface)";
    const stroke = d.stroke ?? d.color ?? (d.fill ? deriveBorder(d.fill) : "var(--pele-border)");
    const dash = d.dash && /^[\d.\s,]+$/.test(d.dash) ? d.dash : null;
    return { fill, stroke, dash };
  }
  if (Object.hasOwn(builtinPalette, key)) {
    return { dash: null, ...builtinPalette[key] };
  }
  if (parseRgb(key) || parseRgba(key)) {
    const color = key.trim();
    return { fill: color, stroke: deriveBorder(color), dash: null };
  }
  console.error(`mermaid-png: ${inputName}: unknown legend key "${key}"`);
  process.exit(1);
};

const isZeroWidth = (cp) =>
  cp === 0x00ad ||
  (cp >= 0x0300 && cp <= 0x036f) ||
  (cp >= 0x200b && cp <= 0x200f) ||
  (cp >= 0xfe00 && cp <= 0xfe0f) ||
  cp === 0xfeff ||
  (cp >= 0xe0100 && cp <= 0xe01ef);

const isWideGlyph = (cp) =>
  cp === 0x2014 ||
  cp === 0x2026 ||
  (cp >= 0x1100 && cp <= 0x115f) ||
  (cp >= 0x231a && cp <= 0x27bf) ||
  (cp >= 0x2e80 && cp <= 0xa4cf) ||
  (cp >= 0xac00 && cp <= 0xd7a3) ||
  (cp >= 0xf900 && cp <= 0xfaff) ||
  (cp >= 0xfe10 && cp <= 0xfe6f) ||
  (cp >= 0xff00 && cp <= 0xff60) ||
  (cp >= 0xffe0 && cp <= 0xffe6) ||
  (cp >= 0x1f000 && cp <= 0x3ffff);

// Conservative pixel width estimate at 13px sans-serif, including CJK/fullwidth/emoji and
// uppercase non-ASCII scripts (e.g., Cyrillic/Greek) so legend text never clips.
const measureText13 = (txt) => {
  let w = 0;
  for (const ch of txt) {
    const cp = ch.codePointAt(0);
    if (isZeroWidth(cp)) continue;
    if (isWideGlyph(cp)) w += 14.5;
    else if (cp > 0x7f) w += /\p{Lu}/u.test(ch) ? 12.5 : 9.5;
    else if ("ilI1.,:;|!'` ".includes(ch)) w += 3.8;
    else if ("fjrt()-/".includes(ch)) w += 4.8;
    else if ("mwMW@%".includes(ch)) w += 12.6;
    else if (ch >= "A" && ch <= "Z") w += 9.8;
    else w += 7.4;
  }
  return Math.ceil(w);
};

const appendLegend = (markup, src, inputName, type) => {
  const scanned = scanMermaid(src, type);
  const rawItems = parseLegend(scanned.comments, inputName);
  if (!rawItems.length) return markup;
  const openTagMatch = markup.match(/<svg\b[^>]*>/);
  if (!openTagMatch) return markup;
  const vbMatch = openTagMatch[0].match(/\bviewBox="([^"]+)"/);
  if (!vbMatch) return markup;
  const vbParts = vbMatch[1].trim().split(/[\s,]+/).map(Number);
  if (vbParts.length !== 4 || vbParts.some((n) => !Number.isFinite(n))) return markup;
  const [vx, vy, vw, vh] = vbParts;

  const classDefs = parseClassDefs(scanned.statements);
  const items = rawItems.map((it) => ({
    ...it,
    style: resolveLegendStyle(it.key, classDefs, inputName),
  }));

  const fontSize = 13;
  const swatchW = 14;
  const swatchH = 14;
  const swatchGap = 7;
  const itemGap = 20;
  const padX = 16;
  const rowH = 26;
  const topGap = 16;
  const afterDivider = 14;
  const bottomPad = 14;

  const availW = Math.max(vw - padX * 2, 160);
  const rows = [];
  let row = [], rowW = 0;
  for (const it of items) {
    const w = swatchW + swatchGap + measureText13(it.label);
    if (row.length > 0 && rowW + itemGap + w > availW) {
      rows.push({ items: row, width: rowW });
      row = [];
      rowW = 0;
    }
    row.push({ ...it, width: w });
    rowW = row.length === 1 ? w : rowW + itemGap + w;
  }
  if (row.length) rows.push({ items: row, width: rowW });

  const maxRowW = Math.max(...rows.map((r) => r.width));
  const newVw = Math.max(vw, maxRowW + padX * 2);
  const newVx = Number((vx - (newVw - vw) / 2).toFixed(2));
  const legendH = topGap + afterDivider + (rows.length - 1) * rowH + swatchH + bottomPad;
  const newVh = vh + legendH;

  let nextOpenTag = openTagMatch[0]
    .replace(/\bviewBox="[^"]+"/, `viewBox="${newVx} ${vy} ${newVw} ${newVh}"`)
    .replace(/\bwidth="[\d.]+"/, `width="${newVw}"`)
    .replace(/\bheight="[\d.]+"/, `height="${newVh}"`);
  markup = markup.slice(0, openTagMatch.index) + nextOpenTag + markup.slice(openTagMatch.index + openTagMatch[0].length);

  const dividerY = vy + vh + topGap;
  const startY = dividerY + afterDivider;
  const parts = [
    `<g class="pele-legend" font-family="var(--pele-font)" font-size="${fontSize}">`,
    `<line x1="${(newVx + padX).toFixed(1)}" y1="${dividerY.toFixed(1)}" x2="${(newVx + newVw - padX).toFixed(1)}" y2="${dividerY.toFixed(1)}" stroke="color-mix(in srgb, var(--pele-border) 45%, var(--pele-bg))" stroke-width="1"/>`,
  ];

  rows.forEach((r, ri) => {
    let x = newVx + Math.max(padX, (newVw - r.width) / 2);
    const y = startY + ri * rowH;
    for (const it of r.items) {
      const dashAttr = it.style.dash ? ` stroke-dasharray="${escXml(it.style.dash)}"` : "";
      parts.push(
        `<rect x="${x.toFixed(1)}" y="${y.toFixed(1)}" width="${swatchW}" height="${swatchH}" rx="3.5" fill="${escXml(it.style.fill)}" stroke="${escXml(it.style.stroke)}" stroke-width="1.5"${dashAttr}/>`
      );
      parts.push(
        `<text x="${(x + swatchW + swatchGap).toFixed(1)}" y="${(y + swatchH / 2 + 0.5).toFixed(1)}" dominant-baseline="central" fill="var(--pele-muted)">${escXml(it.label)}</text>`
      );
      x += it.width + itemGap;
    }
  });
  parts.push(`</g>`);
  return markup.replace(/<\/svg>\s*$/, () => `${parts.join("")}\n</svg>`);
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
svg = appendLegend(svg, source, input, type);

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
