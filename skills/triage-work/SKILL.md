---
name: triage-work
description: "Review a work dashboard or task backlog with the user, using bounded evidence recall before each question, one-at-a-time decisions, and verified owner updates. Use when asked to triage Needs review or In progress entries, reconcile stale checkpoints, or work through old tasks."
---

# Triage work

Help the user decide what still needs attention, without making them reconstruct old tasks. Before each decision, read enough saved evidence to explain the task, recommend an outcome and ask only the question that is left.

## Choose the tasks

- **Read the list definition.** Read the applicable instructions and the actual view or list definition.
- **List the exact matches.** Apply the view's own global and local filters. Do not substitute a nearby board's workspace or filename restrictions. For an optional context board, follow [work records](../references/work-records.md) and its metadata contract.
- **Save the starting list.** Record the count, the selected paths, the source dates and the time you looked.
- **Keep that list fixed.** Decisions will change the rows. Report a later verified count, and any new triage record, separately.
- **Say what is missing.** Report malformed metadata, missing sources and a live view you could not check. Files show saved records, not the app's cache or what a task is doing now.
- **Keep scheduled jobs separate.** Completing a setup task does not disable its schedule.
- **Do not assume test records are disposable.** Synthetic records can be useful tests.

## Stay inside your permissions

- **One workspace at a time.** Triage grants no work in another workspace and no writes to files another owner holds.
- **Confirm each permission separately.** Read, write, messaging and delegation are four permissions. Keep any exception for work the user owns directly.
- **Leave private sources closed.** Do not load private memory repositories, raw conversation histories, secrets or project code unless the task explicitly includes them.
- **Check before you create a triage record.** Read the existing authoritative record and your permissions first. Keep the decision list in chat for a short session. Otherwise save it in the authorized task checkpoint.

## Read the evidence before asking

1. **Start with the task's work record.** For shared work, use [resumption evidence](../references/saving-and-resuming.md#resumption-evidence).
2. **Make one check if a question remains.** Keep it small and read-only. Do it yourself or give it to a subagent, before you present the decision.
3. **Check the evidence yourself.** Open the cited sources that the recommendation depends on. You stay responsible for the recommendation, even when a helper did the reading.

Reuse a result that is still sufficient and unchanged. Do not launch a helper again for every short reply.

### Brief a helper

Load [delegated execution](../delegated-execution/SKILL.md) and its model policy, and use the child-task protocol the harness supports.

- **Give it one question.** Include the outcome, the evidence you need, the exact paths it may read and when to stop.
- **Say where to look.** It starts with the work record or legacy owner. It follows only the current linked evidence and decision sections that answer the question.
- **Set its limits.** No writes, subagents, messages to owners, polling of workers, running of saved commands or reports to anyone else. A saved link names a source and grants no further access.
- **Respect a ban on helpers.** This skill cannot override one. If helpers are banned or unavailable, say so and use the saved evidence you may read. Do not pretend a helper ran, create a top-level thread or switch runners to get around the limit.

Ask the helper to return:

- The task, its authoritative source file and its actual owner. Say so when one is unknown.
- What the task is for, in plain language, and the dates of the latest relevant evidence.
- What work finished, what was accepted, and the exact question that remains.
- Whether a later decision already settled or replaced the old next action, with the source.
- Conflicts, gaps and confidence, then a recommended outcome and its limits.

### Judge the evidence

- **Old does not mean stale.** Age alone proves nothing.
- **Keep different facts apart.** Passing tests, a finished agent run, a delivered message and the user's acceptance are four separate facts.
- **Do not trust a saved status as live.** A note that says "worker running" does not show that it runs now.
- **Report what you cannot settle.** Do not widen the search without permission.

## Discuss one task at a time

Present each decision as [decisions](../decisions/SKILL.md) says.

- **Explain, then ask.** Say what the task did before you ask whether it is done. Use short, plain sentences.
- **Recommend an outcome** when the evidence supports one.
- **Keep audit detail in the report.** Do not repeat it in every turn.
- **Pick one when asked where to start.** If the user asks where to start or what to do next across the backlog, name the single task with the highest priority or the one most ready. Give one sentence of reason, in the [next action reply format](../references/next-action.md#reply-format).
- **Answer "what is that?" yourself.** When the user asks that or says "I don't remember", answer from the evidence you found. If you need another permitted check, make it before you ask for a decision.

Example:

> This changed the report layout. The task thread already checked it and reported the result. The old review request remains in the record. I recommend marking the layout task done, keeping wider rollout separate. Agree?

Read the answer against the exact question you just asked:

- **Done:** record completion or acceptance only for the scope you presented. Closing a record does not show that unfinished implementation, reviews, lessons or experiments happened.
- **Keep/open:** keep the task. Do not restart or contact its worker.
- **Next/skip:** leave its status and gates unchanged and move on.
- **Already deployed/delivered:** record this as the user's report. Do not redeploy, and do not claim you verified it.

Then record the decision:

- **Ask again only when the scope is unclear.** Do not reopen a settled decision.
- **Save the details.** Record the question, the exact answer, its source, its date and how precise that date is, the scope and the action that depends on it.
- **Never invent a time for the answer.** The time you relayed or saved it is not the time the user answered.

## Plan while triaging

- **Follow the planning rules.** When an item turns into planning, follow [saved planning artifacts](../references/work-lifecycle.md#saved-planning-artifacts) for a saved outline or plan. Follow [item switching](../references/work-lifecycle.md#switch-items-in-a-mixed-conversation) before you move on.
- **Name the current item.** When you return to an item, resume the document that already holds its plan or decisions.
- **Keep rough discussion light.** It needs no new thread, workflow or record per topic.
- **Keep each item's decisions with that item.** The same goes for its open questions and permissions. A yes to one question does not settle the others.

Updates to an owner's records still need the permissions in the next section.

## Update the records

Follow [pause for human review](../references/artifact-review.md#pause-for-human-review) when a person must decide, and [checkpoints](../references/saving-and-resuming.md#checkpoint-before-context-is-lost) for what to save.

### Before a write

- **Permission to audit is not permission to write.** With audit permission alone, propose status changes and do not apply them. A write needs an explicit grant for that item.
- **Reread before each permitted write.** Read the main record again, and check for ownership conflicts or changes since you last read it. For shared changes, check [ownership and claims](../references/saving-and-resuming.md#resume-and-hand-off).
- **Do not overwrite another writer.** If someone else owns the change, use the authorized handoff route.
- **Confirm who receives a message.** Do this before you message a task thread or wake an old worker. An ID in a note grants no permission.

### Close or keep a task

- **Thread:** when the work has its own thread, apply the decision with the host's tool for organizing threads, if it has one. In T3, use `t3_thread_organize`. Continue unsets settled. Park snoozes until the agreed date. Close settles the thread.
- **Record:** write the closure even when the work has no thread.
  - **New record:** set the status to `done` or `dropped`, and write the Closure line with the date, evidence and approver.
  - **Legacy record, only for an authorized administrative completion:** use the existing schema's complete status, and set progress from the user's decision. Clear the pending actions and blockers that the decision settled.
- **Reason:** say that the user's decision ended the task. Do not say that missing technical work passed.
- **History:** keep it, along with any scope that is incomplete or not approved. When you revise an old claim about execution or a checkout, mark it as historical.
- **Limits of the closure:** keep real open gates that the decision did not cover. Do not mark a whole standing role complete to close one setup item.
- **Nothing else follows.** Source work, Git, PR or tracker operations, schedule changes, archiving and deletion each need their own permission.

### Track each decision

- **Name the task by a stable ID,** not only by its position in the list.
- **Save what the update needs:** the source and version you reviewed, the decision and its exact scope, who may update the record, the send request ID and its receipt, and whether the update was verified.
- **Use only these states:** decided, not sent, sent, update confirmed, or blocked/unknown.
- **Delivery is not an update.** "Queued" or "started" shows only that the message arrived. It does not show that the owner processed it or saved a new status.
- **Settle an unknown result before you retry.** Then retry with the same request ID. Never resend only because no reply came.

## Verify and hand back

- **Read the record after the update,** when permitted. Check that it is the right task, its status, its pending fields, who made the decision, the evidence and limits it keeps, and its local links.
- **Label what an owner reports.** An owner's completion report is evidence. Mark it "owner-reported" if you did not read the saved record yourself.
- **Do not claim more than you checked.** Say the dashboard is updated only after you confirm the record behind it. Do not promise that delayed processing will finish.
- **Check pending updates only when authorized.** Use a limited number of supported receipt or result checks. Do not poll, start a watcher, wake an owner or add a schedule.
- **Keep an unverified update pending.** Name what stopped you, instead of claiming success.
- **Follow any existing contract** that says how to report results.

End with these counts:

- decisions the user made;
- updates confirmed;
- updates pending or blocked;
- items kept open;
- items skipped.

Say which counts are part of another, so that a decided task is not mistaken for a verified change. Keep the starting list and its evidence dates as they were. Report a new view count only after you list the view again. Follow-on work waits for its own permission.
