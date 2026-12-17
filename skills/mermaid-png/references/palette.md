# Palette

PNG output uses a calm light theme: pale shape fills, soft borders, and muted chart colors. Add
color by meaning on top of it with these classes, so a reader can see the main path or the failures
before reading labels.

## Rules

- **Color only what carries meaning.** Leave other shapes in the default theme.
- **Use at most 5 classes** in one figure.
- **Keep one meaning per class** across a set of figures, so `bad` is always a failure.
- **Put non-obvious color keys inside the image.** Use a `%% legend:` comment (see
  [Legends](#legends)). Never explain colors in captions, PR bodies, or surrounding text.
- **Do not rely on hue alone.** Only `done` (solid) and `legacy` (dashed) differ without color.
  Label failure paths and other states in text too.

## Classes

For diagram types that support `classDef` (flowchart, swimlane, agentflow, state, ER, block,
class, requirement, use case, and treemap; quadrant also accepts `classDef` for `color:` only),
paste the lines you use after the diagram header. Other diagram types use dedicated tags, inline
`style`, or automatic series colors, or reject or misparse `classDef` (see the table below).

```text
classDef start fill:#eaf1fb,stroke:#8fb0dc,color:#1f4e8c
classDef active fill:#e9f5ee,stroke:#8cc4a2,color:#1e5e3a
classDef pending fill:#fdf5e3,stroke:#e3c27a,color:#7a5410
classDef done fill:#2e7d4f,stroke:#2e7d4f,color:#ffffff
classDef bad fill:#fbeceb,stroke:#e3a19b,color:#9b2c25
classDef external fill:#f3eefb,stroke:#b9a3dc,color:#5b3a8a
classDef store fill:#e8f5f6,stroke:#8cc7cc,color:#1d5c63
classDef legacy fill:#f3f4f5,stroke:#b8bcc1,color:#5f6368,stroke-dasharray:4 3
```

| Class      | Meaning                                                            |
| ---------- | ------------------------------------------------------------------ |
| `start`    | Entry points, first states, the component the figure is about      |
| `active`   | The normal path, running states, success on the way                |
| `pending`  | Waiting, stopping, retrying, queued work                           |
| `done`     | The final good state                                               |
| `bad`      | Errors, rejections, timeouts, failure paths                        |
| `external` | Systems or services owned by someone else                          |
| `store`    | Databases, topics, queues, files                                   |
| `legacy`   | Old paths and tables that remain but are no longer the main design |

## Legends

Add a `%% legend:` comment anywhere in the `.mmd` source to render a bottom legend strip inside both
`.png` and `.html` output:

```text
%% legend: start=Our API, external=Vendor API, store=Database, legacy=Old path, bad=Failure
```

Keys match declared `classDef` names first (preserving fill, stroke, and `stroke-dasharray`), then
the 8 built-in palette names above (so `sequenceDiagram` `rect` and `box` blocks work without
`classDef`), then raw `#hex`, `rgb(...)`, or `rgba(...)` colors. Unknown keys or malformed entries
fail the render.

- **Opt-in for non-obvious colors only.** Add `%% legend:` only when two or more colors carry
  meaning that labels do not already state (such as `external`, `store`, or `legacy`). Skip it for
  single-color highlights or obvious green/red states with clear text labels.
- **No legends in captions or surrounding text.** Keep color explanations inside the rendered image.
- **Skip native-legend charts.** Never add `%% legend:` on `pie`, `journey`, or any chart that
  already renders its own legend.
- **Match what is drawn (max 5, domain labels).** List only colors used in that figure, capped at 5.
  Use 1 to 3 word domain labels (`Vendor API`, `Old path`) instead of class names (`external`,
  `legacy`).

## Apply classes by diagram type

| Diagram                                                  | How                                                                                                                                                                                                                                                                                                                                   |
| -------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Flowchart                                                | `A[Label]:::bad` (put `:::` before `@{ ... }` on shape-data nodes), `class A,B bad`, or `style A ...`. Color an edge with `linkStyle 2 stroke:#b4473f`, counting edges from 0                                                                                                                                                         |
| Swimlane                                                 | Same as flowchart (`A[Label]:::bad`, `class A bad`, `style A ...`, `linkStyle 0 ...`). Lanes (`subgraph Name`) also accept `class Name bad` and `style Name ...`                                                                                                                                                                      |
| Agentflow                                                | Node shapes (`task`, `tool`, `input`, `decision`, `refdoc`, `action`) and `flow` groups tint from series colors by kind. Override nodes with `a["Label"]:::bad@{ shape: task }`, `class a bad`, or `style a ...`; override `flow` groups with `class flowId bad` or `style flowId ...`; color edges with `linkStyle 0 stroke:#b4473f` |
| State                                                    | `class ERROR,REJECTED bad` after the transitions                                                                                                                                                                                                                                                                                      |
| ER, block                                                | `class Name bad`, or `style Name fill:#fbeceb,stroke:#e3a19b,color:#9b2c25`                                                                                                                                                                                                                                                           |
| Class                                                    | Declare `class Name:::bad`, add `cssClass "Name" bad`, or use `style Name fill:#fbeceb,stroke:#e3a19b,color:#9b2c25`. `Name:::bad` alone is a parse error, and `class Name bad` declares a new class                                                                                                                                  |
| Requirement                                              | `requirement Name:::bad { ... }`, `class Name bad`, or `style Name fill:#fbeceb,stroke:#e3a19b,color:#9b2c25` on requirements and elements (`linkStyle` is unsupported)                                                                                                                                                               |
| Use case                                                 | `actor User:::bad`, `UseCase("Label"):::bad`, `systemBoundary Sys:::bad`, `class Name bad`, or `style Name fill:#fbeceb,stroke:#e3a19b,color:#9b2c25` (`linkStyle` is unsupported)                                                                                                                                                    |
| Sequence                                                 | Participants take the theme color. Group them with `box rgb(234,241,251) Label`, and mark a phase with `rect rgb(251,236,235)` ... `end`. Rejects `classDef`                                                                                                                                                                          |
| Gantt                                                    | Use the `done`, `active`, and `crit` task tags. A `done` bar is a pale fill with a border; `crit` uses the theme's muted red. Rejects `classDef`                                                                                                                                                                                      |
| Kanban                                                   | Mark card urgency with `@{ priority: "Very High" }` or `"High"` (muted red left stripe) and `"Low"` or `"Very Low"` (muted grey stripe). Rejects `:::class`, and treats `classDef`/`style` lines as labels                                                                                                                            |
| Tree view                                                | Highlight a row with `:::highlight` (`App.tsx :::highlight`) to tint it with the accent color. Treats `classDef` lines as node names                                                                                                                                                                                                  |
| Treemap                                                  | Uses the theme's series colors by default. Override sections or leaves with `classDef` and `"Section":::bad` or `"Leaf": 3:::bad` (rejects `style`)                                                                                                                                                                                   |
| Venn                                                     | Uses the theme's series colors by default. Override sets or unions with `style A fill:#fbeceb,stroke:#e3a19b,color:#9b2c25` or `style A,B ...` (rejects `classDef`)                                                                                                                                                                   |
| Pie, xychart, sankey, timeline, gitGraph, radar, mindmap | The theme's series colors apply in order: muted blue, amber, green, red, purple, teal, pink, grey (`mindmap` reads `classDef`/`style` lines as node text)                                                                                                                                                                             |
| Journey                                                  | Actor dots and legend take the theme's series colors in order; tasks and sections use the theme surface                                                                                                                                                                                                                               |
| Cynefin                                                  | The five domains tint from series 1–5 (`complex` blue, `complicated` amber, `clear` green, `chaotic` red, `confusion` purple). Rejects `classDef` and `style`                                                                                                                                                                         |
| Event modeling                                           | Element kinds tint from series colors (`cmd` blue, `evt` amber, `rmo` green, `pcr` pink; `ui` uses the neutral surface). Rejects `classDef` and `style`                                                                                                                                                                               |
| C4                                                       | `UpdateElementStyle(id, $bgColor="#fbeceb", $fontColor="#9b2c25", $borderColor="#e3a19b")` or `UpdateRelStyle(from, to, $lineColor="#b4473f", $textColor="#9b2c25")`                                                                                                                                                                  |
| Quadrant                                                 | `classDef bad color: #b4473f` with `Point:::bad: [0.3, 0.6]`, or inline `Point: [0.3, 0.6] color: #b4473f`                                                                                                                                                                                                                            |
| Architecture, ishikawa, packet, railroad, wardley        | No per-shape color. The theme applies (`wardley` sourcing annotations `(build)`, `(buy)`, `(outsource)`, and `(market)` use neutral theme shades; `ishikawa` parses `classDef`/`style` lines as text nodes)                                                                                                                           |

For `rect` and `box`, use the fill of a class as `rgb()`:

| Class      | `rgb()`            |
| ---------- | ------------------ |
| `start`    | `rgb(234,241,251)` |
| `active`   | `rgb(233,245,238)` |
| `pending`  | `rgb(253,245,227)` |
| `done`     | `rgb(46,125,79)`   |
| `bad`      | `rgb(251,236,235)` |
| `external` | `rgb(243,238,251)` |
| `store`    | `rgb(232,245,246)` |
| `legacy`   | `rgb(243,244,245)` |

## Not supported

Pele ignores general shape theme settings such as `primaryColor`, `mainBkg`, and `lineColor` in
`%%{init: ...}%%` or front matter `config.themeVariables`, as well as diagram styling options for
`packet` (`startByteColor`), `treeView` (`labelColor`, `lineColor`), and `usecase` (`colorScheme`,
`theme: redux-color`). Chart series variables (`pie1`..`pie8`, `xyChart.plotColorPalette`,
`git0`..`git7`, `cScale0`..`cScale8`, and `venn1`..`venn8`) do override the PNG series defaults.
Use literal colors in `classDef` rather than `var()`. Flowchart, swimlane, agentflow, ER,
requirement, and quadrant reject `var()` in `classDef`, while state, block, class, use case, and
treemap accept `var(--pele-*)`; literal colors work across all of them.
