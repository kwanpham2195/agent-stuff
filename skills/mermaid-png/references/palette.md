# Palette

PNG output uses a calm light theme: pale shape fills, soft borders, and muted chart colors. Add
color by meaning on top of it with these classes, so a reader can see the main path or the failures
before reading labels.

## Rules

- **Color only what carries meaning.** Leave other shapes in the default theme.
- **Use at most 5 classes** in one figure.
- **Keep one meaning per class** across a set of figures, so `bad` is always a failure.
- **Explain colors that are not obvious** in the caption or the text around the figure.
- **Do not rely on hue alone.** Only `done` (solid) and `legacy` (dashed) differ without color.
  Label failure paths and other states in text too.

## Classes

For diagram types that support `classDef` (flowchart, state, ER, block, and class), paste the lines
you use after the diagram header. Sequence and Gantt diagrams reject `classDef`. Use the table below
instead.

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

## Apply classes by diagram type

| Diagram                                                                 | How                                                                                                                                                                                                  |
| ----------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Flowchart                                                               | `A[Label]:::bad`, or `class A,B bad`. Color an edge with `linkStyle 2 stroke:#b4473f`, counting edges from 0                                                                                         |
| State                                                                   | `class ERROR,REJECTED bad` after the transitions                                                                                                                                                     |
| ER, block                                                               | `class Name bad`, or `style Name fill:#fbeceb,stroke:#e3a19b,color:#9b2c25`                                                                                                                          |
| Class                                                                   | Declare `class Name:::bad`, add `cssClass "Name" bad`, or use `style Name fill:#fbeceb,stroke:#e3a19b,color:#9b2c25`. `Name:::bad` alone is a parse error, and `class Name bad` declares a new class |
| Sequence                                                                | Participants take the theme color. Group them with `box rgb(234,241,251) Label`, and mark a phase with `rect rgb(251,236,235)` ... `end`                                                             |
| Gantt                                                                   | Use the `done`, `active` and `crit` task tags. A `done` bar is a pale fill with a border                                                                                                             |
| Pie, xychart, sankey, timeline, gitGraph, radar, treemap, mindmap, venn | The theme's series colors apply in order: muted blue, amber, green, red, purple, teal, pink, grey                                                                                                    |
| C4                                                                      | `UpdateElementStyle(id, $bgColor="#fbeceb", $fontColor="#9b2c25", $borderColor="#e3a19b")` or `UpdateRelStyle(from, to, $lineColor="#b4473f", $textColor="#9b2c25")`                                 |
| Quadrant                                                                | `classDef bad color: #b4473f` with `Point:::bad: [0.3, 0.6]`, or inline `Point: [0.3, 0.6] color: #b4473f`                                                                                           |
| Architecture, journey                                                   | No per-shape color. The theme applies                                                                                                                                                                |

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
`%%{init: ...}%%` or front matter `config.themeVariables`. Chart series variables (`pie1`..`pie8`,
`xyChart.plotColorPalette`, `git0`..`git7`, `cScale0`..`cScale8`, and `venn1`..`venn8`) do override
the PNG series defaults. `classDef` values must be literal colors, not `var()`.
