---
name: create-and-push
description: Format, lint, test, commit, and push repository changes. If the log skill is available, also create an Obsidian log entry and commit plus push the vault log. Use when the user asks for create-and-push, commit and push after checks, release current changes, or finish by pushing code and log.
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
   - If the user requested e2e, or the change touches DB/runtime/process boundaries where e2e is the proof, use the documented tagged command: `task generate` then `go test -tags=e2e ./apps/backend/internal/app ./apps/backend/internal/database`.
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

## Obsidian Log Workflow

If the `log` skill is available in the session, use it after the code commit succeeds:

1. Create or update the daily log in the Obsidian vault using the `log` skill rules.
2. Include the code commit branch, hash, and message in the log entry.
3. In the vault repository, run:
   - `git status --short`
   - `git add -A`
   - `git commit -m "docs: log <project> release"` if there are changes
   - `git push` only when the current branch has an upstream
4. Keep code repository and vault repository commits separate.

If the `log` skill is not available, skip logging and say so in the final response.

## Final Response

Keep the final response short:

- Checks run and result.
- Code commit hash and pushed branch.
- Vault log commit hash and push result, or why logging was skipped.
- Any residual risk, skipped e2e, or uncommitted files.
