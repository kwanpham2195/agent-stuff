// Draw a Mermaid file as an SVG that rsvg-convert can rasterize.
// Usage: node mermaid-png.mjs <pele.js> <input.mmd> <output.svg>
//
// Pele colors every shape with CSS custom properties (var(--pele-*)), which rsvg-convert ignores,
// so shapes come out black. Replace each var() with its value before writing the SVG.
import { readFileSync, writeFileSync } from "node:fs";
import { pathToFileURL } from "node:url";

const [pelePath, input, output] = process.argv.slice(2);
const { render, PeleError } = await import(pathToFileURL(pelePath).href);

// Pele's defaults reject large charts; these are sized for large diagrams.
const options = { fontSize: 16, limit: 1_000_000, outputLimit: 8_000_000, maxEdges: 10_000 };
// Light theme for PNG output. Shapes without a class get pale fills, and chart series use hues
// close to the classDef palette in references/palette.md. Each series color keeps white chart
// labels at 4.5:1 contrast or better; SVG-declared chart themeVariables override these defaults.
const theme = {
  "--pele-font": "Helvetica, Arial, sans-serif", "--pele-font-mono": "Menlo, monospace",
  "--pele-fg": "#1f2937", "--pele-muted": "#5f6b7a", "--pele-line": "#5b6779",
  "--pele-surface": "#f5f7fa", "--pele-surface-alt": "#fafbfd", "--pele-border": "#b4c2d6",
  "--pele-accent": "#3d6fa6", "--pele-critical": "#b4473f",
  "--pele-series-1": "#3d6fa6", "--pele-series-2": "#a8661b", "--pele-series-3": "#2f7d4f",
  "--pele-series-4": "#b4473f", "--pele-series-5": "#7a52a8", "--pele-series-6": "#2a7a85",
  "--pele-series-7": "#a64d79", "--pele-series-8": "#6b7280",
};

let svg;
try {
  ({ svg } = render(readFileSync(input, "utf8"), options));
} catch (e) {
  if (!(e instanceof PeleError)) throw e;
  console.error(`mermaid-png: ${input}: ${e.message}`);
  process.exit(1);
}

// An .html output keeps Pele's CSS variables and maps them to the chat's theme variables,
// so the diagram follows light and dark themes in an in-chat HTML frame.
if (output.endsWith(".html")) {
  const map = {
    "--pele-bg": "transparent", "--pele-fg": "var(--foreground)", "--pele-muted": "var(--muted-foreground)",
    "--pele-line": "var(--foreground)", "--pele-surface": "var(--card)", "--pele-surface-alt": "var(--secondary)",
    "--pele-border": "var(--border)", "--pele-accent": "var(--chart-1)", "--pele-radius": "6px",
    "--pele-font": "var(--font-sans)", "--pele-font-mono": "var(--font-mono)",
  };
  const vars = Object.entries(map).map(([k, v]) => `${k}:${v}`).join(";");
  writeFileSync(output, `<!doctype html><html><head><meta charset="utf-8"><style>.diagram{${vars}}.diagram svg{display:block;width:100%;height:auto}</style></head><body><div class="diagram">${svg}</div></body></html>\n`);
  process.exit(0);
}

// A value may hold one level of nested parentheses, such as var(--pele-bg,#fff).
const value = String.raw`(?:[^;"()]|\([^()]*(?:\([^()]*\))?[^()]*\))+`;
const props = { ...theme };
const rootStyle = svg.match(/<svg\b[^>]*>/)?.[0].match(/\bstyle="([^"]*)"/)?.[1] ?? "";
for (const [, name, v] of rootStyle.matchAll(new RegExp(String.raw`(--[\w-]+)\s*:\s*(${value})`, "g"))) {
  props[name] = v.trim();
}
const varCall = /var\(\s*(--[\w-]+)\s*(?:,\s*([^()]*(?:\([^()]*\))?[^()]*))?\)/g;
const resolve = (s) => {
  for (let i = 0, prev; i < 16 && prev !== s; i++) {
    prev = s;
    s = s.replace(varCall, (_, name, fallback) => props[name] ?? (fallback ?? "").trim());
  }
  return s;
};
for (const name of Object.keys(props)) props[name] = resolve(props[name]);
svg = resolve(svg);

const left = svg.match(/var\(|color-mix\(|<style/);
if (left) console.error(`mermaid-png: ${input}: SVG still uses ${left[0]}; check the PNG for black shapes`);
writeFileSync(output, svg);
