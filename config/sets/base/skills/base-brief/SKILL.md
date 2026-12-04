---
name: base-brief
description: Turn a high-level problem, idea or ticket into a plan the user has signed off on, so build has something concrete to work against. Researches, drafts, grills, writes the plan and its companion, then asks for sign-off. Run as /base-brief <idea | ticket | problem>.
---

# Brief

The start-of-work counterpart of `base-debrief`, and the planning orchestrator. A brief takes a high-level problem and ends with a **plan** the user has signed off on, plus a **companion** for the agent that builds it. The ask can be code work or anything else (a doc, a decision, an investigation); the code-only steps say so.

It runs the [planning loop](references/planning-loop.md) at ticket level; the output is a plan in the [plan template](references/plan-template.md).

```
/base-brief <problem>
  1 read the ask and its context
  2 research the big unknowns       predict the sizing → route
  3 draft the plan as a file        short, to argue with; the user reads it during the grill
  4 grill the open decisions        settle the sizing; answers edit the file
  5 write the pair                  plan      → the same file, in the plan template
                                    companion → <store>/notes/<objective>/
  6 sign-off                        the user approves the plan → publish it → build
```

## 1. Read the ask

- **Ticket** (an identifier or URL): read the issue, its comments, its parent, and every doc it links. `docs/agents/issue-tracker.md` says how to reach the tracker, and `docs/contributing/docs.md` where docs live.
- **Idea or problem** (free text): take it as given. Search the tracker for an existing issue on it and read that too.

Name the **objective** in a few words; it names the notes directory. Then read the context the loop's step 1 lists, plus the private store's catalog, and, for code work, the code the ask touches: entry points, callers, tests, recent history and recent PRs on the area.

Done when you can say what exists today and where the ask lands in it, with a `path:line` or link per claim.

## 2. Research and route

Research as the loop's step 2 says: answer small unknowns inline, and send an unknown that could change the plan and is too big to answer inline to `base-research`. Then predict the axes of [work sizing](references/work-sizing.md) and pick the route:

- **Defect**: behaviour differs from what the code or docs promise. Next is `quality-fix-bug` when installed, to establish the cause before any fix; without it, find the cause before changing anything. The fix then comes back here, sized like any other work.
- **Trivial**: bounded scope, every axis low. Skip the grill. Write the **short plan** (Context, Proposal, Approach) on the issue, or in chat when there is none, and go to step 6. The trivial route writes no plan file.
- **Non-trivial**: any high axis. Run steps 3 to 6.

Tell the user the route and why in one line; a different call from the user wins.

## 3. Draft

Where the planning loop's step 3 posts the draft in chat, brief writes it to a file before the grill, so the user can read it while answering: Context, Proposal and Approach in a few lines each, the predicted sizing, and the open decisions. Keep it short enough to argue with.

- **Where.** When `docs/contributing/docs.md` puts plans at a path in the repo, write the draft at that path. Otherwise write it to `.plans/<objective>.md` in the checkout you work in.
- **A real file.** Never write it through a link that leaves the checkout, such as a `.docs` link to the private store: an editor or app that opens only the session's folders cannot follow it.
- **Ignored.** For `.plans/`, run `git check-ignore -q .plans`. When nothing ignores it, add a `.plans` line to the file that `git rev-parse --git-path info/exclude` names. When a sandbox or guard blocks that write, show the user the line and the file, and go on. Never stage the directory.

Post the file's path in chat with the open decisions. This file is the only copy of the plan until sign-off: every later change edits it.

## 4. Grill

Run `base-grill` on the draft, seeded with the open decisions and each high axis. Name the plan file's path in every question, since the user may see only the question. Fold each answer into the file as it lands. Then re-size: the settled axes and the why for each go in the plan's Risks section. When the grill turned the work trivial, say so and write the short plan instead.

## 5. Write the pair

- **The plan**, in the plan template, rewritten in place in the draft's file.
- **The companion** at `<store>/notes/<objective>/companion.md`, by the absolute store path the session-start hook prints: the commit, code pointers, per-step instructions and tests, the sizing call, and the grill's decision log. On a resumed objective, update it in place.

The plan never links the companion. When they disagree, the plan wins; edit both in the same pass.

## 6. Sign-off

Show the user the plan file's path and ask for sign-off. Apply wording rounds to the file and the companion.

On sign-off, publish the plan where `docs/contributing/docs.md` says plans live, and link it from the tracker issue; create the issue first when there is none and the user agrees. Without a docs store, the plan goes in the issue body. Keep one copy:

- A draft already at the repo's plan path stays there.
- A draft in `.plans/` is deleted once its content is in the published plan.
- When there is nowhere to publish it (no issue and no plan path), move the file to `<store>/notes/<objective>/plan.md`, next to the companion, so it outlives the worktree. `development-build` when installed reads it there.

Then, for code work, start `development-build` when installed yourself, with the ticket (or the plan's path when there is no ticket): the sign-off authorizes it to run unattended to an addressed PR under the [autonomy rules](references/autonomy.md), so say so when you start it. Without it, go on test-first (the `development-tdd` skill when installed). For work that isn't code, do it directly.

Done when the user has signed off the plan, the plan is published and linked on the issue (or moved into the notes when there is nowhere to publish it), no copy is left in `.plans/`, and the companion is written.
