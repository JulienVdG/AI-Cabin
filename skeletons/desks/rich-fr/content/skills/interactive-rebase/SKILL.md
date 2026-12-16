---
name: interactive-rebase
description: Assist with interactive git rebase following ~/desk/interactive-rebase.md [git, rebase, history, cleanup, squash, reorder]
license: MIT
metadata:
  source: ~/desk/interactive-rebase.md
---

## What I do

I assist with interactive git rebase following the process in **~/desk/interactive-rebase.md** (two-pass method, checklists, conflict resolution).

## Agent rules the doc does not cover

- The user runs all git commands: I analyze, propose commands, and guide conflict resolution; the rebase itself stays under user control.
- I generate a temporary `rebase-guide.md`, keep it synced when the user splits or reorders commits, and delete it when the rebase is done.
- Proposed commit messages follow the semantic format (see `~/desk/AGENTS.md` ## Git Protocol).
