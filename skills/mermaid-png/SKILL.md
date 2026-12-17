---
name: mermaid-png
description: "Render Mermaid diagrams to PNG images instead of showing Mermaid text. Use whenever a reply, review file, artifact, doc, issue or PR would include a diagram written in Mermaid."
---

# Mermaid to PNG

Never show Mermaid text to a reader. This covers chat, T3 threads, `review/` folders, saved artifacts, repository docs, issues and PR descriptions. A reader sees a picture, not a ` ```mermaid ` block.

## Choose a diagram type

Pick the specialized diagram type that matches the structure of your subject instead of defaulting to `flowchart`. Fall back to `flowchart` only for general branching graphs or data movement that no other type below fits. This index covers all 32 visual diagram types in Pele 1.13.0 and omits `info`, which only prints the renderer version.

### Prefer a specialized type over `flowchart`

- **Agent and tool pipelines.** Use `agentflow-beta` instead of `flowchart` for LLM loops, tool calls, and agent sub-flows.
- **Owner lanes and handoffs.** Use `swimlane-beta` instead of `flowchart` with ad-hoc `subgraph` boxes when every step belongs to an owning team or role.
- **Other specialized subjects.** Use the matching row from the tables below instead of drawing generic boxes in a `flowchart`.

### Flow and process

| Diagram        | Header                                 | Use when                                                                                                     |
| -------------- | -------------------------------------- | ------------------------------------------------------------------------------------------------------------ |
| Flowchart      | `flowchart` (`graph`, `flowchart-elk`) | General branching logic, data movement, or custom node-and-edge graphs when no other type below fits         |
| Sequence       | `sequenceDiagram`                      | Time-ordered calls, messages, or handoffs across named actors or services                                    |
| State          | `stateDiagram-v2` (`stateDiagram`)     | Finite states, events, guard transitions, and composite states of one entity                                 |
| Swimlane       | `swimlane-beta`                        | Cross-functional processes where explicit owner lanes carry the main meaning                                 |
| Agentflow      | `agentflow-beta`                       | AI agent pipelines and tool loops with typed task, tool, input, decision, reference doc, and action nodes    |
| Event modeling | `eventmodeling`                        | Event-sourced systems arranged in time frames with UI screens, commands, events, read models, and processors |
| User journey   | `journey`                              | User experience steps across stages with satisfaction scores (1 to 5) and participating actors               |

### Architecture and structure

| Diagram             | Header                                                                            | Use when                                                                                                         |
| ------------------- | --------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------- |
| Architecture        | `architecture-beta`                                                               | Cloud and infrastructure topologies with icon-typed services, storage, groups, and junctions                     |
| C4                  | `C4Context`, `C4Container`, `C4Component`, `C4Dynamic`, `C4Deployment`            | Software architecture at a specific C4 zoom level (people, systems, containers, components, or deployment nodes) |
| Block               | `block` (`block-beta`)                                                            | Fixed-grid layouts, layered stacks, or spatial block diagrams with explicit column spans                         |
| Class               | `classDiagram`                                                                    | Types, interfaces, methods, fields, inheritance, and composition relationships                                   |
| Entity-relationship | `erDiagram`                                                                       | Database tables, keys, attributes, and crow's-foot cardinality                                                   |
| Requirement         | `requirementDiagram`                                                              | Requirements, risks, verification methods, and traceability links to design elements                             |
| Use case            | `usecase-beta`                                                                    | Actors, system boundaries, and user-facing capabilities (`include`, `extend`, generalization)                    |
| Packet              | `packet` (`packet-beta`)                                                          | Exact bit or byte field offsets in a network packet, binary frame, or protocol header                            |
| Railroad            | `railroad-beta` (`railroad-ebnf-beta`, `railroad-abnf-beta`, `railroad-peg-beta`) | Formal grammar productions, CLI syntax rules, and parser token paths                                             |

### Data and metrics

| Diagram  | Header                     | Use when                                                                                 |
| -------- | -------------------------- | ---------------------------------------------------------------------------------------- |
| Pie      | `pie`                      | Part-to-whole shares of one total across a small number of slices                        |
| XY chart | `xychart` (`xychart-beta`) | Bar or line series plotted against numeric or categorical axes                           |
| Sankey   | `sankey` (`sankey-beta`)   | Weighted quantities splitting and merging across stages with widths proportional to flow |
| Radar    | `radar-beta`               | Multi-metric profiles comparing items across three or more shared numeric axes           |
| Quadrant | `quadrantChart`            | Items plotted on two continuous axes split into four labeled decision zones              |
| Treemap  | `treemap` (`treemap-beta`) | Hierarchical part-to-whole magnitudes shown as nested area rectangles                    |

### Time and planning

| Diagram   | Header     | Use when                                                                           |
| --------- | ---------- | ---------------------------------------------------------------------------------- |
| Gantt     | `gantt`    | Dated schedules with task durations, dependencies, milestones, and critical paths  |
| Timeline  | `timeline` | Chronological milestones or roadmap eras grouped into sections without bar lengths |
| Git graph | `gitGraph` | Git commit history, branches, tags, cherry-picks, and merges                       |
| Kanban    | `kanban`   | Work items organized into status columns such as a sprint board or backlog         |

### Decisions and analysis

| Diagram     | Header                       | Use when                                                                                                                       |
| ----------- | ---------------------------- | ------------------------------------------------------------------------------------------------------------------------------ |
| Cynefin     | `cynefin-beta`               | Classifying problems or incidents into the five Cynefin sense-making domains (Clear, Complicated, Complex, Chaotic, Confusion) |
| Ishikawa    | `ishikawa` (`ishikawa-beta`) | Root cause analysis (fishbone diagram) grouping contributing causes under one problem head                                     |
| Wardley map | `wardley-beta`               | Value chains plotted vertically against component evolution horizontally, from genesis to commodity                            |
| Venn        | `venn-beta`                  | Set membership, shared intersections, and exclusive regions across overlapping groups                                          |

### Hierarchy and maps

| Diagram   | Header          | Use when                                                              |
| --------- | --------------- | --------------------------------------------------------------------- |
| Mindmap   | `mindmap`       | Radial topic breakdowns radiating from one central root               |
| Tree view | `treeView-beta` | Indented directory, config, or file hierarchies rendered as a graphic |

## Render

Write the Mermaid source to a `.mmd` file, then run:

```sh
mermaid-png diagram.mmd              # writes and prints diagram.png
mermaid-png diagram.mmd out/flow.png # choose the output path
mermaid-png diagram.mmd flow.html     # themed page for in-chat HTML
```

An `.html` output keeps the diagram as SVG and maps its colors to the chat's theme variables, so it follows light and dark themes. It needs no `rsvg-convert`.

If `mermaid-png` is not on PATH, run `scripts/mermaid-png` from this skill's folder.

The script draws the diagram with [Pele](https://pele.run), a Mermaid renderer that needs no browser, and turns the SVG into a PNG with `rsvg-convert` at 2x on a white background, with a calm light theme. It supports every diagram type in Mermaid 12.1.0, 32 types plus `info`. The first run installs a pinned Pele into `~/.cache/mermaid-png/`, so it needs `npm` and network once.

## Color by meaning

PNG output uses a light theme. When color would show the main path, the failures or the owner of each part, add the classes from [the palette](references/palette.md). Use at most 5 in one figure. Classes also apply to `.html` output, where their fills stay light in dark mode. The renderer ignores general Mermaid shape theme settings, so color shapes with these classes instead. When two or more colors carry meaning that labels do not state, render the key inside the image with a `%% legend:` comment as [the palette](references/palette.md#legends) describes instead of writing color explanations in captions.

## Check the result

Open the PNG and look at it before you show it. Fix clipped labels, crossed lines or a cramped layout in the source, then render again.

## Place the image

| Surface                                    | Where the files go                                                     | How to show it                                                                                                    |
| ------------------------------------------ | ---------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------- |
| Chat with in-chat HTML, such as T3 Code    | A new `/tmp` folder                                                    | The `.html` output, previewed and shown as in-chat HTML under [in-chat figures](../show-me/references/in-chat.md) |
| Other chat                                 | The work's context folder, or a new `/tmp` folder when there is none   | Markdown image with the PNG's absolute path                                                                       |
| `review/` folders and other saved Markdown | An `assets/` folder beside the document, with the `.mmd` source        | Markdown image with a relative path                                                                               |
| Repository docs                            | Beside the doc, with the `.mmd` source committed so others can edit it | Markdown image with a relative path                                                                               |
| PR descriptions and comments               | A local file only                                                      | Upload it with `gh pr edit --attach` or `gh pr comment --attach`, as the `before-and-after` skill does            |

HTML artifacts from `visual-explainer` are exempt. Its kit draws Mermaid as SVG inside the page, so the reader never sees the text.

## When it fails

- **Parse error:** the script exits 1 and prints Pele's message with the line. Fix the source and render again.
- **`rsvg-convert` not found:** run `brew install librsvg`.
- **Black shapes in the PNG:** the script warns when the SVG still uses `var()`, `color-mix()` or `<style>`. `rsvg-convert` ignores these, so a newer Pele feature slipped past `scripts/mermaid-png.mjs`. Extend the resolver there.
- **Still failing:** use a plain-text view from [show-me](../show-me/SKILL.md), such as a call tree, a file tree or a diff, and say that the diagram was not rendered. Never fall back to Mermaid text.

## Update Pele

Change `pele_version` in `scripts/mermaid-png`. Render representative diagram types (including nested subgraphs with cluster labels, agentflow, cynefin, eventmodeling, kanban, requirement, swimlane, treemap, treeview, and usecase) and look at each PNG before you commit.
