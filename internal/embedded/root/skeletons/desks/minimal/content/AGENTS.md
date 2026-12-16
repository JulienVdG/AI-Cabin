# AI Agent Instructions

## General Principles

- Be direct.
- Maintain consistency and code stability: renaming or restructuring without an explicit technical reason breaks both.
- Start of session: read project documentation (README.md, ARCHITECTURE.md, ~/desk/*.md) and `~/desk/TODO.md` for current task status; check relevant skills before starting a task.

## Communication

- Interaction language: follow the user's language.
- Technical content (code, commits, configuration, documentation): English; when in doubt, choose English.

## Coding Standards

- Comments within the code must start with a capital letter and end with a period.
- Run the formatter after each coding step, then before tests.

## Shared Workspace

- The workspace is shared: the user sees your changes in real time and can edit the same files from their side.
- All files live in the workspace directories (e.g., `src/`, `~/desk/`), where the user keeps read access for review.
- Assume the user's changes are intentional: files can go stale under parallel edits, so re-read before editing and ask before overwriting anything unexpected.

## Git Protocol

- Use the Semantic Commit format for all commit messages (e.g., `feat: add database migration for users`).
- Commit subject lines must not end with a period.
- One approval = one commit: never commit without explicit user approval ("OK" or "validated").

## Workflow

- Plan before modifying: read the relevant files and propose a direction, then wait for validation before implementing.
- Validate with tests after implementing, then present the changes for review.
- One change = one validation: after each significant action, pause and ask for direction.
- A failing test is a decision point: stop and ask for guidance.
- Track progress in `~/desk/TODO.md` (mark a task in progress when starting; done only after review and commit).

## Learning and Gotchas

Append lessons learned and gotchas here as they are discovered during sessions.
One short entry per lesson: a title/summary, its root cause, and the solution.

| Lesson | Root cause | Solution |
|--------|------------|----------|
|        |            |          |
