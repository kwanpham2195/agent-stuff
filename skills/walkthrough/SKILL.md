---
name: walkthrough
description: Walk the user through code or a change in chat, one chapter per reply. Use for walkthroughs of a PR, branch, commit, diff, or code area.
---

# Walkthrough

Guide the user through a fixed snapshot of code or a change, one chapter per reply. Use plain prose, short paragraphs and concrete examples.

- **Read-only.** You may write only the private walkthrough state. Do not post comments, approve, change remote review state, edit code or commit. You may suggest a follow-up, but do not act on it during the walkthrough.
- **Code flows.** To explain a flow, use [show-me](../show-me/SKILL.md) to introduce the capability, the actors and the entry point. Then trace a scenario.
- **Saved visuals.** For a saved HTML visual, use [visual-explainer](../visual-explainer/SKILL.md) when requested.

Neither `show-me` nor `visual-explainer` replaces the chapter by chapter chat below.

## 1. Pick the source

Infer the source from the request:

- a GitHub PR, with `gh`;
- a Bitbucket PR, with `bb`;
- a branch against its base;
- uncommitted changes;
- a commit or a range;
- existing code in a file, directory, feature or flow.

A request to walk through code, with no change named, means the code itself: entry points, call flow and key types.

When the user names nothing:

1. Use the current branch against its base, if it has commits ahead.
2. Otherwise use the uncommitted changes.
3. If there are none, ask what to cover.

Take the base from the PR or the repository's conventions. Do not guess when it is unclear. Ask only when the intended source is truly ambiguous.

## 2. Capture the snapshot

Capture the source once, before planning. Never edit the source to capture it.

- **Always record** the repository, the source and scope, the head and base SHAs where they apply, and the exact patch or code used.
- **Uncommitted changes:** save the staged and unstaged content and the relevant untracked files in private state, with hashes. A HEAD SHA alone does not pin them.
- **Existing code:** pin the revision, and capture any relevant working tree content.
- **Excerpts:** keep enough evidence to reproduce each one, including old and new line numbers for deletions.

## 3. Plan the chapters

Build chapters of related sections from the snapshot.

- **Reuse a layer manifest.** Look for a validated manifest from [pull-request-layer-manifest](../pull-request-layer-manifest/SKILL.md) for the same base and head. If one exists:
  - Use its primary layers as the chapters and its sublayers as the sections. Split a long layer across chapters.
  - Open with a chapter that presents its overview, product changes, internal changes and architecture, as that skill describes.
- **Keep chapters small.** Aim for at most four sections or 150 cited lines of diff or code. Split longer material into more chapters.
- **Fill each section.** Give it a title, two to four sentences that explain the behavior, and the exact cited hunks or excerpts with file and line numbers.
- **List every hunk of a diff.** Record how many you did not cite and which files they are in. Keep the list, so the user can ask about them. Uncited does not mean unimportant.

## 4. Save the state

Save a small private JSON file outside the repository. Never put state in the source repository.

- **Where:** the active workspace's work record when one exists. Otherwise use a dated file in a private agent state directory, consistent with [work records](../references/work-records.md).
- **What:** the snapshot or the location of the private evidence, with hashes; the revision; the chapter and section plan; the current chapter; the reviewed sections; and the list of uncited hunks.
- **On failure:** if the capture or the save fails, say so. Do not claim that the walkthrough can resume.

## 5. Present a chapter

Present one chapter per reply:

1. **Header.** Write a line such as `Chapter 2 of 4 · Sections 3–5`, then the chapter title. Leave review counts out.
2. **Sections.** For each one, give its short explanation and the exact cited excerpts in fenced `diff` or language blocks, with file paths and line numbers.
3. **Next line.** End with one line that names the next chapter, for example `Next: Chapter 3, sign-in and retries`. After the last chapter, say the walkthrough is complete.

- **Use a table for parallel value changes,** such as mapping rows, config entries or field renames. Show the input, the old value and the new value instead of raw diff lines. Cite the file and lines once.
- **Do not add a note about uncited hunks to each chapter.** Mention them only when the user asks or at the end of the walkthrough.

## 6. Follow the user

- **Plain words move the walkthrough,** such as "next", "go back", "skip tests" or "show uncovered hunks in" a file. Save the position when it changes. Do not offer hotkeys or command menus.
- **Questions do not advance it.** Answer them in place.
- **The user marks a section reviewed.** Do it only when they say it looks good. Save the mark locally, and let them change it.

On `continue the walkthrough`, load the saved plan and progress. If several saved walkthroughs could match, ask which one.

Before each continuation or move, compare the source's current head with the recorded one. Compare captured working tree content too, when it is relevant.

- **It changed:** say the walkthrough is outdated and offer to rebuild. Rebuild only on request, with fresh progress. Do not mix revisions or silently replace the plan.
- **You cannot check it:** say you do not know whether it is current. Do not present it as current.
