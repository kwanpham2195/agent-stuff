# Artifact review and approval

Read this before producing or reviewing an artifact, or when work must wait for a person's decision.

## What gets a review

The kind of work decides whether it gets a review. A review comes before the commit, and before the
work is published, installed or put to use.

| Work                                                                                                                                       | Review                                                                                                  |
| ------------------------------------------------------------------------------------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------- |
| Secrets, sign-in or permissions. Git and agent hooks, and safety guards. Deleting or migrating data. Code that sends, publishes or deploys | Full: review, fix and recheck up to the round limit                                                     |
| Other code and configuration. Instructions that agents load, such as `AGENTS.md` and skills                                                | One review. Recheck only the fix for a blocking defect                                                  |
| Text published outside the workspace, such as docs, issues and PR text                                                                     | One review. PR text goes in the same review as its code                                                 |
| Plans, designs, research, reports and chat answers                                                                                         | None, unless the user asks or a step that is hard to undo depends on it                                 |
| Experiments that nothing relies on yet, such as prototypes and shadow modes                                                                | One review for security holes, data loss and crashes. Review it as code when people start to rely on it |
| Work records and decision entries                                                                                                          | None                                                                                                    |

Formatting and typo fixes that change no behavior or meaning get none, in any file. The user's own review instructions and round limits win over this table.

When work fits two rows, use the one with more review. What the change touches decides the row, not
how sure the author is. When unsure, choose the row with more review. A repository can name its risky
paths in its `AGENTS.md`.

## Artifact review

Load the instructions for every artifact. Run steps 3 to 5 when the table above asks for a review.

1. **Load.** Before producing an artifact, the task owner picks its instructions from
   [what to load](lifecycle-phases.md#what-to-load). The author reads them first, whether the author
   is the task owner or a subagent.
2. **Produce.** The task owner writes it inline or delegates it. A subagent author returns its work
   uncommitted. Its task owner arranges any review, then commits or resumes the author to commit.
3. **Review.** A fresh agent that did not do the work, on the
   [reviewer model](../delegated-execution/references/model-policy.md#reviewer-model), reads the
   same instructions plus the review skill in [what to load](lifecycle-phases.md#what-to-load). Give
   it the request, accepted decisions, sources, the exact version and any open objections. Leave out
   the author's conversation. It edits nothing. Start the brief with
   `review-of: <work-id> target=<artifact> rev=<revision>`, where `rev` is the commit that holds the
   reviewed version. Before each review or recheck launch, write `review round N of M` in the work
   record. M is the limit the user set, otherwise 2: one review and one recheck. At the limit,
   launch no more reviews. Report open defects and ask the user whether to allow one more round.
4. **Fix.** Fix accepted findings. When the table asks for a recheck, run a targeted one
   within the limit in step 3. Otherwise verify the fix yourself. The task owner decides disputed findings and reports each rejection with its evidence. A
   confirmed open defect holds the commit, publishing and dependent work; report it with the result.
   After two failed corrections, use [iterate according to the question](work-lifecycle.md#iterate-according-to-the-question).
5. **Release.** One review covers the commits of one slice. Then continue within the user's authorization and
   stop only at [human review](#pause-for-human-review) and the other approval rules.

A request to work inline limits who produces the work. Treat "do it yourself" and "do not delegate"
as requests to work inline. They do not stop the reviewer. Of the user's requests, only a ban on
helpers or subagents stops it. An independent reviewer may also be unavailable, for example when
the harness cannot start another agent or a contract forbids helpers.

When a required review cannot run, label the result "not independently reviewed" in chat and local
records. Hold the commit, publishing and dependent work until a review runs or the user accepts that
version without one. A request that bans helpers and asks for a commit accepts it for that commit. A
contract the user approved, such as a scheduled job's, may accept it in advance for its own commits.
It must say so explicitly. Say in the handback when you commit without a required review. Never put the label in commit messages, PRs, comments or other published
artifacts.

## Pause for human review

Pause before dependent work when the user asks to review an artifact or response before proceeding,
when choosing between proposals requires their judgment, or when the acceptance contract requires
human approval. A request to draft a plan, prototype, or proposal for discussion ends with that
deliverable for review unless the user also authorizes the next step. Do not impose a new approval
gate on ordinary completed work whose scope and acceptance are already clear.

Before requesting review, finish the artifact to the agreed review depth: check its facts, links,
relevant rendering or interactions, and label unverified claims and open questions. Do not ask the
user to review unfinished scaffolding unless rough work was requested. If readiness is blocked,
explain the limitation and the narrower question they can answer.

Present the artifact or response with enough context to decide:

```text
Review: path/link or the response below; version/iteration when relevant
Decision needed: the specific question or approval requested
Evidence: focused visual, example, or verification result
Options / recommendation: only when a choice is needed
Would change this: evidence that would change the recommendation and the smallest check, when applicable
Waiting on your answer: dependent actions that will not proceed yet
Independent work: only if already authorized and unaffected by this decision
```

Then end the turn and wait for the actual scoped decision through the [human contact route](work-lifecycle.md#human-contact-and-direct-steering). Do
not announce a pause and continue implementing, publishing, dispatching dependent workers, or
silently revising the review target. For delegated work, stop new dependent dispatches and use the
harness protocol to bring affected running workers to a safe checkpoint; preserve partial work.
Independent work may continue only when already authorized, it cannot prejudice the decision, and
the user did not ask for a full pause. State it explicitly.

Open a review surface only when the user requests it or has an established preference. Follow its
skill. Read the actual decision and notes. Silence, timeout, and closing the surface leave review
pending.

On feedback, identify whether the user approved, requested revisions, rejected the direction, or
asked a question. Answering a question is not approval. A brief "yes" or "go" is sufficient when its
scope is unambiguous; ask when multiple proposals make it unclear. Approval applies to the reviewed
version and stated next actions, not unrelated changes. Material changes to reviewed behavior,
scope, or acceptance need another review unless the user explicitly delegates that decision; routine
corrections within accepted feedback do not need repeated approval.

Once the user answers, record the decision if it meets the
[accepted decision criteria](context-routing.md#accepted-decisions). Resume only the authorized
dependent steps.
