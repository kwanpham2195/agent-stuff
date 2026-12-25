---
name: compound
description: "Turn what a chat learned into lasting workspace docs. Use for /compound, or from retro."
disable-model-invocation: true
---

# Compound

Save hard-won answers from this chat, or a thread the user names, where a later agent will find them.

1. **Pick.** Keep an answer only if someone will need it in three months and would have to repeat
   real work to get it: how something works, how to do it, or why it is that way. Skip plans,
   progress, audits and anything code or docs already say. Outside documents the chat relied on,
   such as a vendor PDF, count too. If nothing passes, say so and stop.
2. **Check it is still true.** Compare each answer with the current code or source, and with later
   messages that may have changed it. For a fact that changes often, such as a count, point to its
   source instead of copying it.
3. **Find its home.** Search the workspace's docs and memory first, and update or correct a match.
   Follow [artifact placement](../references/work-records.md#place-context-and-artifacts) for
   every write. Repository facts go in that repository's docs, and rules go under
   [accepted decisions](../references/context-routing.md#accepted-decisions).
4. **Ask before a new page.** Show each page as one line: the question it answers and where it
   goes. If nobody can answer, list it and don't save it. Update existing pages in the owning
   workspace without asking, within its write grants. Otherwise, including a shared `AGENTS.md` or
   skill, propose the edit.
5. **Write.** One topic per page, named by topic, for a reader who never saw the chat. Put the
   answer first, then its source and the date you checked it. Leave out secrets and personal data.
6. **Make it findable.** Link the page from the index agents already load, worded as the question it
   answers. Don't create a second index.
7. **Commit** under [commit](../commit/SKILL.md). Reply with each page's link and one line on what it
   adds.
