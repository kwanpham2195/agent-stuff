# Progress format

`ledger/progress.json` is the user's briefing on the workstream, not a work log. After a quick read,
the user should be able to explain where the work stands without knowing the implementation. Pick
information for its importance to the user. Use a few consequential developments to show what is
complete, where the work stands, and what blocks delivery. Keep setbacks and uncertainty when they
affect that picture. Link supporting evidence and execution detail from their owning records.

## Shape

```ts
{
  progressEstimate?: number; // 0 to 100; omit during planning
  current: {
    status: string;
    summary: string;
    efforts: Array<{
      id: string;
      title: string;
      description: string;
      agents: Array<{ label: string; assignment: string; thread?: string }>;
    }>;
    remainingWork: string;
  };
  history: Array<{
    id: string;
    recordedAt: string; // UTC, YYYY-MM-DDTHH:MM:SSZ
    title: string;
    description: string;
    kind?: "decision";
  }>;
}
```

## Who updates it

Keep `progress.json` current from planning through delivery. It is the user's main way to follow
the workstream. Keep the summary, efforts, assignments and remaining work current from planning
through delivery. The current owner writes `progress.json`. A helper may prepare an update using
this complete format and return it to the owner. Confirm any ownership transfer before the new owner
writes. Before you end a turn or ask for approval, check whether it needs an update.
`progressEstimate` and `current` change most turns; `history` only sometimes.

## Fields

- **progressEstimate:** your estimate, from 0 to 100, of progress toward the agreed outcome. Omit it
  during planning; start when execution starts.
- **current:** the workstream as it stands now, written for someone returning after time away. Fill
  in every field on each update. Give each field one job: `status` is the headline, `summary`
  explains what is true and what it means, `efforts` show work underway now, and `remainingWork`
  lists what follows.
- **status:** a short plain-text headline, usually one sentence, that says where the outcome stands,
  for example "Built and tested; final integration remains." A phase label such as "In progress"
  is not enough.
- **summary:** at most 80 words on where the whole workstream stands. Lead with the outcome for the
  user: what is established, what is still uncertain or at risk, and what that means for finishing.
  Do not reintroduce the project. Rewrite it as the state changes; do not archive old versions in
  history. Link each mentioned artifact the user can open from this ledger. Include its status when that
  affects the next action. Keep links to requested outputs and decision material while the user
  still needs them. Use paragraphs and lists to make it easy to
  scan. Do not list efforts or remaining work here. At delivery, summarize the final state:
  completed work, key deliverables, and anything unfinished or waived.
- **efforts:** what agents are trying to accomplish now, grouped around meaningful outcomes, not
  individual commands, administrative steps or one row per agent. `id` identifies an effort across
  updates. Give it a standalone title that names the specific outcome; aim for fewer than eight
  words. Add a short description, usually one or two sentences, of what it is trying to resolve.
  Prefer short prose or simple Markdown. Several agents may contribute to one effort, and one result
  may come from several efforts. Every
  working agent appears in an effort; group small tasks into the effort they serve. During planning,
  efforts may be empty or list investigation work. List only work underway now. Remove an effort
  while all its work is blocked on other work, and list that work under `remainingWork` until it
  resumes.
- **agents:** the agents contributing to an effort. Give each a portable `label` and an `assignment`
  that describes its responsibility, usually in one sentence, not its latest actions. Do not repeat
  working or idle state in the assignment. Include a private thread link only in an authorized
  private record. Omit private thread links from all fields of a shared ledger, including summaries
  and history.
- **remainingWork:** work still required before delivery that no current effort covers: work not
  started or blocked, open findings and final validation. Do not repeat current efforts. Move
  unfinished work here when its effort ends or stops, and list it here until an active effort
  covers it again. Use at most four non-nested Markdown
  bullets, one high-level outcome or blocker each, with no introduction; aim for fewer than ten
  words per bullet. Cover all such work by grouping; when much remains, use broader outcomes, not
  more bullets. Write an empty string when nothing remains.
- **history:** the workstream's story in retrospect: the few developments you would pick to explain
  how it reached this point, oldest first. Let ordinary progress pass through `current` without
  becoming history. Revisit history when an important development changes the story, not because
  more work finished.
  - Describe what became true and why it matters: established results, important discoveries,
    consequential decisions and setbacks. One short paragraph per entry is usually enough.
  - Consolidate related implementation, testing and review into the result they establish, even
    when several agents contributed. Reconsider the history as a whole: merge related entries and
    remove details that no longer deserve their own place.
  - `id` identifies the development across updates. `recordedAt` is when it happened. Keep both
    when you refine an entry.
- **kind:** set `"decision"` on an entry that records something the user decided or approved, and
  link its governing record in the description. Omit it otherwise. Status answers and
  [recall](../../recall/SKILL.md) use the marker to find decisions, then confirm them in the
  promise.

Finishing an effort does not by itself need a history entry. Remove or narrow the effort as its work
ends. An agent finishing or stopping does not by itself establish completion. Do not copy an
effort's activity description into history as its result.

Effort and history titles must make sense without their descriptions. Prefer a short phrase or
sentence. An effort title names the outcome being pursued; a history title states the development
that occurred.

The 80-word summary and the four-bullet limit are hard limits. The other word counts are targets.
Keep scope by grouping and by focusing on what matters to the user, not by leaving out remaining
work or important uncertainty. Use less text when it is enough, and more when a consequential
decision, setback or qualification needs it.

## Writing rules

- `summary`, `remainingWork` and each `description` are Markdown. In the summary and history,
  paragraphs, lists, links, bold, italics, inline code and code blocks are fine. Put small Mermaid
  diagrams in code blocks marked `mermaid`. Put long explanations and evidence in other records and
  link them.
- Write each pull request as its own full URL, without a custom title, issue-style shorthand or a
  range.
- Read the latest file immediately before preparing the replacement. Replace the whole body, and
  parse the replacement as JSON before writing it.
- Frequent updates keep `current` accurate; they should not grow `history` at the same rate.

## Example

Use the workstream's actual event times and accessible record paths. Follow the example's
selectivity and clarity while choosing the entries that fit the work.

```json
{
  "progressEstimate": 60,
  "current": {
    "status": "Import works end to end; scale checks remain.",
    "summary": "Users can upload a CSV and see which rows need fixing. The change is in review at https://github.com/example/contacts/pull/214. Recovery passes the interruption tests, but a million-row import is not yet verified.",
    "efforts": [
      {
        "id": "scale-check",
        "title": "Proving million-row imports keep every row",
        "description": "Run the full import, with an interruption, at the promised size.",
        "agents": [
          {
            "label": "scale-checker",
            "assignment": "Check that every row is imported exactly once."
          }
        ]
      }
    ],
    "remainingWork": "- Fix findings from the scale check.\n- Independent delivery review."
  },
  "history": [
    {
      "id": "plan-approved",
      "recordedAt": "2026-10-23T08:02:17Z",
      "title": "Contact import plan approved",
      "description": "The user approved CSV imports with row-level feedback, safe recovery and support for a million contacts. See [promise](promise.md).",
      "kind": "decision"
    },
    {
      "id": "recovery-setback",
      "recordedAt": "2026-10-23T10:13:52Z",
      "title": "Interrupted imports could lose contacts",
      "description": "A retry could skip rows. Delivery paused until completed rows were tracked."
    }
  ]
}
```
