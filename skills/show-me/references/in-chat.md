# In-chat figures

Draw a figure when position, shape or size helps the reader understand the result faster. Keep
the recommendation, decision and evidence in the reply text. Use one figure per reply and keep
its labels short.

## Choose the format

- Write self-contained HTML for charts, simulations, guided examples, data explorers and UI
  mockups. Use the host's `visualize` skill only when the user invokes it.
- Render standard Mermaid diagrams with [mermaid-png](../../mermaid-png/SKILL.md). Use SVG when
  a diagram needs a layout Mermaid cannot express.
- Use plain text or a Markdown table for comparisons the reader needs to copy.

## Fit the frame

Inline the figure's styles and scripts. Keep the page background transparent for chat. Use
the host's theme variables where available. Keep labels readable at about 360 px and check the
figure at about 728 px as well. Give charts a clear height and let the content size the page.

## Check, then show

In T3 Code, pass the complete HTML to `html_preview`, then show it with `html_render` at the
preview's content height. Check both themes and the primary interaction if the figure has
controls. Inspect rendering and console errors before showing it.

In another host, use its supported HTML renderer. If the user invoked `visualize`, follow that
skill's presentation rules. With no renderer, show the smallest useful Markdown table, PNG
diagram or short explanation.
