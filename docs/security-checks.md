# Dependency security checks

Run the same dependency checks locally and in CI:

```sh
nix develop
task setup
bash tools/verification/security.sh
```

The script checks the entire pnpm workspace, including development dependencies,
the Go module and reachable Go calls, the Zed extension lockfile, and the
standalone tree-sitter grammar package. It installs the pinned Go scanner into
ignored `bin/`; the grammar package gets a temporary lockfile under `.orqflow/`
without executing package installation scripts. Audit findings fail CI.

| Scope | Check | Latest local result |
| --- | --- | --- |
| Web production and development dependencies | `pnpm audit` | No known vulnerabilities |
| Go application and module graph | `govulncheck` 1.8.0 | No known vulnerabilities |
| Zed extension, 86 locked crates | `cargo-audit audit --deny warnings` | No RustSec findings |
| Standalone tree-sitter package | Isolated `npm audit` | No known vulnerabilities |

The 2026-10-03 refresh updates Swagger UI to 5.33.1, Vite to 8.3.2,
Vitest and its coverage provider to 4.1.11, and their affected transitive
dependencies. The Zed extension now locks `anyhow` at 1.0.104, fixing
[RUSTSEC-2026-0190](https://rustsec.org/advisories/RUSTSEC-2026-0190).
No advisory is dismissed or suppressed by the script.

These results describe the advisories available at scan time. They do not
replace application review or scanning a deployed container and its operating
system. [Go's vulnerability tooling](https://go.dev/doc/security/vuln/)
distinguishes reachable vulnerable calls from dependencies elsewhere in the
module graph; the script checks both. GitHub refreshes its dependency alerts
after changes reach the default branch.

See [operations](operations.md) for runtime tokens and deployment configuration,
and [testing](testing.md) for behavior, race, coverage and browser checks.
