---
name: create-and-push
description: Format, lint, test, commit, and push repository changes. Use when the user asks for create-and-push, commit and push after checks, release current changes, or finish by pushing code and log.
---

# Create And Push

Use this skill to publish completed local work. Respect dirty worktrees: never revert unrelated changes and never include files outside the intended scope without checking the diff.

## Code Repository Workflow

1. Read the local `AGENTS.md` and follow repository-specific commands.
2. Inspect state:
   - `git status --short`
   - `git branch --show-current`
   - `git diff --stat`
3. Verify the change:
   - Run `task fmt` when `Taskfile.yml` exists.
   - Run `task lint`.
   - Run `task test`.
   - If formatting changed files, inspect `git diff --stat` again before committing.
4. Commit:
   - Stage only the intended files unless the user explicitly asked to commit everything.
   - Use a short Conventional Commit message.
   - Do not add AI attribution, generated-by footers, or co-author trailers.
5. Push:
   - Push the current branch.
   - If no upstream exists, use `git push -u origin HEAD` when `origin` exists.
   - Report the branch and commit hash.

If checks fail, stop before committing. Summarize the failing command and the relevant error lines.

## Final Response

Keep the final response short:

- Checks run and result.
- Code commit hash and pushed branch.
- Vault log commit hash and push result, or why logging was skipped.
- Any residual risk or uncommitted files.
