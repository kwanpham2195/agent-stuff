# In-chat figures

## Draw only when the picture carries the meaning

Draw when position, shape or size says something words cannot: a flow, an architecture, data moving
between parts, layers of a system, states, or numbers to compare. Write plain chat for everything
else: lists, open questions, status summaries, recommendations, and tables of facts the reader will
copy.

Ask before drawing: would the reader understand this faster from the picture than from three
sentences? If not, write the sentences.

## The reply still answers

The figure supports the reply; it never replaces it. The recommendation, the decision asked for and
the evidence stay in the reply text. A figure that looks finished must not hide missing
verification.

## Make it a real figure

- Follow "Show, don't tell" in [visual-explainer](../../visual-explainer/SKILL.md): one claim per
  figure, draw the mechanism, every arrow gets a verb, every number gets a picture.
- Use shapes, arrows and position. A grid of text cards is not a diagram.
- One figure per reply. For a large system, show one layer per reply and let the reader say when to
  go deeper.
- Keep labels to a few words. Put the exact detail the reader needs, such as a full address or ID,
  in the reply text.

## Choose how to draw

- **Charts, simulations, step-throughs, data explorers and UI mockups**: write self-contained HTML
  and show it as described in [Check, then show](#check-then-show). Use the host's in-chat HTML renderer, when it has one. Use `visualize` only when installed and the user invokes it.
- **Standard diagrams** (sequence, flowchart, state, ER, timeline): write Mermaid and render it with
  `mermaid-png <file>.mmd <file>.html`, as [mermaid-png](../../mermaid-png/SKILL.md) describes.
  Layout is automatic and the colors follow the theme.
- **Hand-drawn SVG** when one element must stand out, such as the messages that involve the reader,
  or when Mermaid cannot express the layout.

For sequence diagrams drawn by hand: solid arrows for calls, dashed arrows with filled heads for
returns, dashed arrows with open heads for one-way events, a labeled frame (`alt`, `opt`, `loop`)
around each branch, and the accent color on one or two messages at most.

## Fit the frame

- Self-contained: inline `<style>` and `<script>`. Do not link `kit.css` or use `<ve-ask>`; the kit
  and replies do not work in the frame.
- Use the harness's theme variables for every color, so light and dark both read well. No page
  background, outer card, banner title or side padding.
- No viewport units and no `height: 100%` on `html` or `body`; give charts fixed pixel heights and
  let content set the page height.
- Design for about 728 px wide, and check that labels stay readable at about 360 px.

## Check, then show

**T3 Code.** Pass complete HTML to `html_preview`. For a requested `visualize` fragment, save it
with the review artifact or in scratch space. Omit `window.openai` controls. Run
`visualize-t3-page.py` if installed, or inline the fragment's required styles and scripts in a complete
HTML page. Preview the page in both themes, and
again after the primary interaction (a pressed, selected or expanded state), because those states
change fills and contrast. Check the screenshot and console, then show the page with `html_render`
at the preview's content height.

**Codex app.** When the user invokes `visualize`, use its content reference. Otherwise use the
no-renderer fallback.

**No HTML renderer.** Use a Markdown table, PNG diagram, or short text explanation.
