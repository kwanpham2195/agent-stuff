---
name: show-me
description: "Explain technical work or prepare developer review artifacts with diagrams, structural diffs, short code, pseudocode, and concrete contracts. Read before showing any figure in chat. Build charts and mockups as self-contained HTML."
---

Make the subject at hand easier to grasp with a visual. Lead with the view rather than an introduction, and keep the text around it short. Pick whichever format is smallest while still carrying the main point.

Show real code directly when it is short and says more than a table, diagram or pseudocode would. It keeps exact names, types, calls and error handling that other formats paraphrase away. Use another format when the code would be long, or when its noise would hide the point.

- Use Markdown tables for dense field comparisons and input/rule/output mappings. Distinguish absent, `null`, empty, and populated values.

Bad: `website = null -> omitted; website = "" -> sent empty`.

Good:

| Input           | Output            |
| --------------- | ----------------- |
| `website: null` | Field omitted     |
| `website: ""`   | Empty string sent |

- Keep readable text decision blocks. Separate cases with blank lines and indent conditions and results.

Bad: `invalid input -> 400; dependency failure -> 502`.

Good:

```text
Invalid input
  -> HTTP 400

Dependency failure
  -> HTTP 502
```

- Show allowed values as an alphabetical list or lookup table. Preserve every value.

Bad: `Pending; Failed; Complete`.

Good:

- `Complete`
- `Failed`
- `Pending`

- Format complete JSON examples in fenced `json` blocks with two-space indentation and separate lines for object members and array items. Preserve values, types, and numeric spelling such as `1.25e2`.

Bad: `{"amount":1.25e2,"tags":["a","b"]}`.

Good:

```json
{
  "amount": 1.25e2,
  "tags": [
    "a",
    "b"
  ]
}
```

- Follow the owning document's required formats. Apply agreed presentation conventions across the requested scope.

- Put each visual next to the brief text it backs up, and include only what bears on the question being asked: the calls, files, props, states, and boundaries involved.

- For a runtime question such as "what calls what", draw a call tree:

```text
handleCheckout
  reserveStock
    lockInventoryRows
    writeReservation
  chargeCard
  sendReceipt
```

- For ownership questions or a sweeping refactor, sketch a shallow directory tree with a comment on each entry:

```text
app/
├── routes/         # maps URLs to handlers
├── billing/        # owns invoices and payments
└── clients/        # wraps outbound API calls
```

- For UI structure, draw the component hierarchy and mark any state or module boundary that affects the answer:

```tsx
<CartScreen> (src/routes/cart.tsx)
  useCartTotals()
  <CartSummary>
    <PromoCodeField> (src/components/promo)
```

- When branching or ordering is the point and the real code is too long or too noisy, write pseudocode:

```text
when(upload arrives)
  if the checksum matches a stored file
    reuse the stored file
  else
    store the bytes
    record the checksum
  reply with the file id
```

- Draw states and transitions, data movement, and interactions between actors as diagrams. Choose each diagram type from [mermaid-png](../mermaid-png/SKILL.md#choose-a-diagram-type) instead of defaulting to a flowchart, then render it with [mermaid-png](../mermaid-png/SKILL.md).

- If a flow has too many parts for one diagram, split it into a short series. Each diagram repeats the one before and adds a single part.

- A `diff` block fits when the reader cares about what changes and already knows the overall shape. Format the diff to look like the subject it modifies.

Components:

```diff
 <CartScreen>
   useCartTotals()
   <CartSummary>
+    <ShippingEstimate />
   <CartFooter>
+    <SavedForLaterList />
```

Directories:

```diff
 app/
 ├── routes/
+│   └── export.ts        # serves the CSV export
 ├── billing/
-└── gateway.ts
+└── gateway/
+    ├── http.ts
+    └── retry.ts
```

Call trees:

```diff
 handleCheckout
   reserveStock
     lockInventoryRows
+    checkBackorderLimit
     writeReservation
-  chargeCard
+  chargeCard
+    recordLedgerEntry
```

Control flow:

```diff
 when(upload arrives)
-  store the bytes
+  if the checksum matches a stored file
+    reuse the stored file
+  else
+    store the bytes
+    record the checksum
```

- Print the code in full if most of it is new, if trimming it would obscure ownership or sequencing, or if the reader wants a shape to copy:

```ts
export const toSlug = (title: string) =>
  title.trim().toLowerCase().replace(/\s+/g, "-")
```

- Build one self-contained HTML page for a chart, simulation, data explorer, UI mockup or
  side-by-side layout. In chat, whenever a figure explains faster than text, show it with the host's
  in-chat HTML renderer, when it has one, under [in-chat figures](references/in-chat.md). For a saved artifact, use
  [visual-explainer](../visual-explainer/SKILL.md) and the authorized review or docs destination.
  Use the product's visual conventions, and real labels and data; label anything invented as an example. Check the layout at narrow and wide
  widths.

## Reviews and walkthroughs

Read [reviews and walkthroughs](references/reviews.md) when you:

- prepare or revise a plan, design, change outline or other artifact that a person reviews or
  discusses
- walk the user through something or explain how it works
- design or evaluate code

## Diagram images

Never show Mermaid text. Choose the diagram type in [mermaid-png](../mermaid-png/SKILL.md#choose-a-diagram-type), then render and place each diagram with [mermaid-png](../mermaid-png/SKILL.md).
