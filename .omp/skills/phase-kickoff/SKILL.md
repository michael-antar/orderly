---
name: phase-kickoff
description: Start a Go-migration phase or sub-step. Loads context, plans the work, and prepares the phase branch after plan approval. Use at the start of every migration session.
---

# Phase kickoff

The user names a phase or sub-step (e.g. `3`, `3a items`). If none was given, ask which one.

## 1. Load context (read, do not skim)

1. `docs/migration-plan.md`: the whole file. Find the target phase, its exit criteria, its status, any phase-log "next steps" left by a previous session, and every open question tagged with this phase.
2. `docs/adr/README.md` and every ADR whose `Phase:` line includes this phase or that the phase section links to.
3. `docs/workflow.md`: the "Implement" watch-list, which applies to you.
4. For phases after the first, the most recent `docs/learning/phase-*.md`, to see how the previous phase actually turned out.

## 2. Check reality

- Run `git status` and `git branch --show-current`. Start a new phase on clean `main`, or resume from the clean branch for the requested phase. Stop if there are staged, unstaged, or untracked changes, a Git operation in progress, a detached HEAD, or an unrelated branch. Do not stash, reset, rebase, or switch branches to clear a blocker.
- Record the starting branch and `HEAD` commit. Keep planning read-only: do not fetch, create, or switch branches before the user approves the plan.
- Check that earlier phases the plan depends on are actually ✅. If the plan says ✅ but the code disagrees, report the mismatch before planning.
- Read the code areas the phase will touch, so the plan rests on what the code does now and not on assumptions.

## 3. Resolve open questions

- Ask the user about every open question tagged for this phase, plus any new ones that came up while reading, in one batch. For each, offer concrete options and a recommendation.
- Answers that are hard to reverse or affect more than this phase must become ADRs. Include writing them as steps in the plan.

## 4. Plan

Write the plan with:

- **Scope.** What this session delivers, mapped to the phase's exit criteria. If the phase is too big for one session (more than about 8–10 steps or several subsystems), propose sub-steps and plan only the first.
- **Branch.** For new work, propose `phase-N-<slug>` or `phase-Na-<slug>` from the phase and scope. For a continuation, name the existing phase branch. Do not ask the user to invent a name.
- **Out of scope.** Anything adjacent that you'll deliberately leave alone.
- **Steps**, in order, naming concrete files, packages, endpoints, and migrations.
- **Verification**, for each exit criterion: the exact command, request, or UI flow that proves it, and what result to expect.
- **Doc updates** that close-out will need to make (plan status, ADRs, `AGENTS.md` sections, learning note topics).
- **Risks.** Data loss, auth or ownership holes, downtime, RAM budget.

Rules:
- Never plan work that contradicts an Accepted ADR. Either follow it, or include a superseding ADR in the plan and flag it explicitly.
- Every new query or endpoint must enforce `user_id` ownership and have a test for it.
- Generated files (`database.types.ts`, OpenAPI codegen output) are always regenerated, never edited by hand.
- Check the plan's "Post-MVP backlog" table for constraints that fall in this phase, and include them. Don't build backlog features themselves during an MVP phase.

Propose the plan and wait for approval.

## 5. Prepare the branch after approval

1. Recheck that the worktree is clean, no Git operation is in progress, and the branch and `HEAD` still match what you planned from. If not, stop and report what changed.
2. If resuming the correct phase branch, keep working on it. Do not recreate or rebase it.
3. For new work, fetch `origin` and compare the planned commit with `origin/main`. If the fetch fails or the commits differ, stop and report it; plan from the updated base before implementing. If the proposed name already exists locally or on `origin`, stop and identify whether it is an existing phase branch to resume. Do not overwrite it or silently pick another name.
4. For new work, create and switch to the approved branch with `git switch --no-track -c <branch> origin/main`. Do not commit to `main` or push the branch as part of kickoff.
5. Once the approved branch is ready, pause before implementation. Tell the user they can run `/ponytail full` in this omp session, then say to continue, or say to continue without Ponytail. Do not ask them to enable it during planning or require it to implement the plan.
