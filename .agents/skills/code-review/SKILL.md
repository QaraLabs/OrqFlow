---
name: code-review
description: Review code changes for bugs, regressions, missing tests, security risks, and maintainability issues. Use when the user asks for code review, review, PR review, diff review, or asks whether changes are safe to merge.
---

# Code Review

Use this skill for a review-only pass. Do not edit files unless the user explicitly asks for fixes after the review.

## Workflow

1. Read the local `AGENTS.md` and follow repository-specific rules.
2. Inspect the review scope:
   - Dirty worktree: `git status --short` and `git diff --stat`.
   - Unstaged/staged changes: `git diff` and `git diff --cached`.
   - Branch/PR review: compare against the requested base branch or PR diff.
3. Identify behavior changes before judging style. Trace the impacted call paths, contracts, generated files, migrations, UI flows, and tests.
4. Run focused read-only checks when useful, but do not format, regenerate, or mutate files during review.
5. Prioritize findings that could break users, corrupt data, hide errors, weaken validation, or leave important behavior untested.

## Output

Lead with findings, ordered by severity. Use file and line references.

Format:

```markdown
**Findings**
- High: [path/to/file.go](/abs/path/path/to/file.go:123) Explanation of the bug, the scenario that triggers it, and why it matters.
- Medium: ...

**Open Questions**
- ...

**Summary**
Short context only after findings. If there are no findings, say that clearly and mention residual risk or test gaps.
```

Rules:

- Be concrete. Tie every finding to a reproducible behavior or credible failure mode.
- Do not list style nits unless they hide a real risk.
- Do not praise the code before findings.
- If verification was not run, say so and explain why.
- If no issues are found, state `No findings.` and mention the strongest checks or files reviewed.

## OrqFlow Focus Areas

For this repository, pay special attention to:

- `Taskfile.yml` command behavior and whether commands mutate ignored local state unexpectedly.
- `.orq` parser, validation, generator, LSP, grammar, and docs staying aligned.
- Runtime request pinning by workflow snapshot/commit hash.
- Service task HTTP execution and reserved `_orqflow` metadata not leaking into user mutations.
- Operator UI readability and runtime graph edge/text overlap.
- Generated files being updated when parser/generator/schema inputs change.
- Fast tests staying DB-free and DB-backed e2e tests staying behind the documented tagged command.
