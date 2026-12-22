---
name: ketchup
description: "Catch the user up on what changed in this chat since the user's last message, then walk the user through every call waiting on the user, one per message. Use for /ketchup."
disable-model-invocation: true
---

# Ketchup

Catch the user up on what changed in this chat since the last message the user wrote before `/ketchup`. For an earlier session or compaction, use [recall](../recall/SKILL.md#what-the-user-may-have-missed). Then walk the user through every call waiting on the user. Notifications and subagent results are not the user's messages. Assume the user remembers the user's last message and nothing after it.

Reply as [catch-up](../catch-up/SKILL.md) says, and ask each call as [decisions](../decisions/SKILL.md) says.

## Gather what changed

Keep the turn read-only. Do not change code, start an app or job, post anything, write a checkpoint, message another thread, or spawn a helper. Collect:

- your own work since the user's last message, subagent reports, and messages from anyone else in this chat;
- the current state of each PR, CI run, thread and agent this chat touched;
- unanswered questions in this thread, including questions raised before the user’s last message. Leave the record untouched.

Check each number you show against its source, and say so when you correct one.

An action item is a call or step only the user can take: a product choice, an approval, an irreversible action, access you lack, or a human gate from [pause for human review](../references/artifact-review.md#pause-for-human-review). Include every one still waiting, even if raised before the user's last message. Work you can do yourself is not an action item. Never invent a call to fill the reply. Silence, a closed review UI or a helper's recommendation is not an answer, so keep that ask open. A step the user did not ask for and the work does not need is not an action item. If such a step is irreversible and waiting on the user, give it one line and no visual.

One call can cover many items, such as each PR in a set awaiting merge. When one decision settles a whole group, such as many fields with the same fix, give the group one bullet and list its members inline. For each item collect its link, what it changes for users, the evidence behind your pick, its risk, and your pick. Write "unknown" for a fact the call needs and you lack. Leave out a link you do not have.

## Write the reply

Give a catch-up of what changed since the user's last message, as [catch-up](../catch-up/SKILL.md) says. Count every waiting action item in it; never drop one to fit the word budget. If nothing happened and nothing waits, say so and stop.

Then take the action items one at a time as [decisions](../decisions/SKILL.md) says, starting with the first in the same reply. When one call settles a group, such as each PR in a set awaiting merge, make it one decision and list the members inline. Use what you collected for each item: its link, what it changes for users, the evidence, its risk and your pick. Keep proposals distinct from accepted decisions.
