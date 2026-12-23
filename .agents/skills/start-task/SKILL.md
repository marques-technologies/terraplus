---
name: start-task
description: Start work on an issue or idea in terraplus on a clean branch. Use when the user asks to begin a feature, fix or issue.
---

# Start a task

1. `git status` and `git fetch origin`. If there are changes you did not make, ask before touching them.
2. Find the issue (`gh issue list --search ...`). If there is none, offer to create it.
3. Check `ROADMAP.md`. If the task belongs to a later stage, say so before starting.
4. Create `<type>/<issue>-<slug>` from `origin/main`.
5. Read the matching part of `docs/product/spec.md`, then say what will change and which REVIEW items it touches.
