# Go And Generation

## Common Go Rules

- Keep files `gofumpt`-clean and imports aligned with the project `gci` settings.
- Prefer local package patterns over new style or new abstractions.
- Use `context.Context` as the first parameter for I/O-bound operations.
- Keep business logic, transport logic, and storage logic in separate layers.
- Return early for edge cases and keep the happy path straight through.
- Preserve DB-facing types at repository boundaries unless there is a deliberate mapping step.
- Group adjacent local variable declarations with `var (...)` when they form one setup block, and leave a blank line between that block and the next statement.
- Prefer an input/options struct when a function needs more than three parameters. Keep short, obvious helper signatures only when the call site is clearer than a struct literal.
- For logging scope constants, start the function with `const fn = "package.Struct.Func"` or `const fn = "package.func"`. Do not use full filesystem-like paths; if the dotted name would have more than three segments, reduce it to package, receiver or type when present, and function.
- Do not add tiny one-line helper functions just to wrap simple struct literals, nullable field conversion, or direct field reads. Prefer writing the literal inline, using the existing package/library helper, or using a small local block when it is only needed once.

## Generated Code

- Never hand-edit generated code unless the user asks for generated output only.
- Change SQL in source query files, not SQLC output.
- Change mock source interfaces, then regenerate mocks.
- Keep generated output in the same change when the project normally tracks it.

## Verification

- Prefer focused package-level or single-test runs while iterating.
- Run project-local formatters after non-trivial Go changes.
- Run the narrowest meaningful test or build before finishing.
- When a change crosses repositories, verify each affected repository separately.
- If a repository lacks documented automation, fall back to `go test ./...` or `go build ./...` inside that repository.
