
<!-- BACKLOG.MD GUIDELINES START -->
<!-- backlog.md-instructions-version: 2.0.0 -->
## Backlog.md

This project uses Backlog.md for tasks (plans, acceptance criteria, Q&A), drafts, milestones, docs and project decisions.

- `backlog agent-instructions` — Start here for Backlog work.
- `backlog <command> --help` — Commands and options (record changes via CLI only).
<!-- BACKLOG.MD GUIDELINES END -->

## Git Workflow (git-flow-next)

This repository uses `git-flow-next` with the `classic` preset (`main`, `develop`, `feature/`, `bugfix/`, `release/`, `hotfix/`). Shared configuration is tracked in `.gitflow` (run `git flow config sync` after cloning).

- Check the active setup with `git flow overview`.
- Never commit directly to `main` (updates go only through `git flow release` or `git flow hotfix`).
- Small, low-risk changes may be committed directly to `develop`: `backlog/` updates, docs (`README.md`, `AGENTS.md`), `.gitignore`, typos, comments, formatting, or trivial single-file tweaks that do not alter behavior (tests must still pass).
- All `TASK-*` implementations, new features, behavioral changes, and multi-file edits must use a topic branch: `git flow feature start <task-id>-<short-slug>` (e.g. `git flow feature start task-1-project-setup`) or `git flow bugfix start <short-slug>`.
- Keep branches up to date with `git flow update`; resolve conflicts using `git flow continue` or `git flow abort`.
- Use `git flow release start <version>` / `git flow release finish <version>` for milestone releases (e.g. `0.1.0`).
- Do not run `git flow ... finish` without passing tests and explicit user confirmation.

## Grilling & Interactive Questions

- During grilling or design interviews (including `/grill-me`, `grilling`, `grill-me`, and `grill-with-docs`), ask **one question at a time** — do not batch multiple questions (`Q1`, `Q2`, ...) in a single turn.
- Always use the interactive multiple-choice question tool (`ask_question` or equivalent structured choice UI) with clear options and the recommended choice listed first.
- Keep `Backlog.md` (`backlog` CLI) as the single source of truth for tasks, docs, and project decisions (ADRs); do not create competing `docs/adr/` or tracker files.


<!-- groma:start -->
<!-- groma-instructions-version: 2.0.0 -->
## Architecture map (Groma)

This map covers the project's parts, files, connections, and flows. It can be incomplete or out of date; then the code is right.

- Before searching code for structure, flows, or where changes go, use a separate shell call to run alone (no pipe or chain): `groma view --plain`.
- That starts at the top level; open any listed system, container, group, part, or flow with `groma view <id> --plain`.
- See a file's part and connections with `groma view <path> --plain`.
- Skip it for local edits in known files or unrelated work.
- Change `groma/` only with the `groma` CLI (see `groma agent-instructions`).
<!-- groma:end -->
