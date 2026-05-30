# Go And Generation

This note covers technical Go/generation details. Repository-wide agent behavior lives in `AGENTS.md`.

## Common Go Rules

- Keep files `gofumpt`-clean and imports aligned with the project `gci` settings.
- Prefer local package patterns over new style or new abstractions.
- Use `context.Context` as the first parameter for I/O-bound operations.
- Keep business logic, transport logic, and storage logic in separate layers.
- Return early for edge cases and keep the happy path straight through.
- Preserve DB-facing types at repository boundaries unless there is a deliberate mapping step.
- Group adjacent local variable declarations with `var (...)` when they form one setup block, and leave a blank line between that block and the next statement.
- Prefer an input/options struct when a function needs more than three parameters. Keep short, obvious helper signatures only when the call site is clearer than a struct literal.
- For logging scope constants, start the function with `const fn = "package.Struct.Func"` or `const fn = "package.func"`. Do not use full filesystem-like paths; if the dotted name would have more than three segments, reduce it to package, receiver/type when present, and function.
- Do not add tiny one-line helper functions solely to wrap simple struct literals, nullable field conversion, or direct field reads.

## Generated Code

- Generated files are committed.
- Never hand-edit generated code unless the user asks for generated output only.
- `task generate` repairs missing or edited generated artifacts by running SQLC, contract generation, and `go generate ./...`.
- SQL changes belong in `apps/backend/db/queries/*.sql` and `apps/backend/db/migrations/*.sql`, not SQLC output.
- SQLC changes require `task generate`.
- `.orq` parsing, validation, generation, or `examples/orders-mini/workflow.orq` changes require focused parser/contract/generator tests plus `task generate`.
- The example contract generation guard includes `contract.gateway.yaml`; keep it in expected artifact lists with `contract.proto`, `contract.pb.go`, `contract_grpc.pb.go`, `contract.pb.gw.go`, and `contract.swagger.json`.

## Contract Generator Details

- `packages/go/orqgen` is the Go contract generator.
- `packages/go/orqcontract.KebabName` is the shared naming source for block IDs, topics, receiver paths, route names, and generated identifiers that need kebab/snake transformations.
- The generator has a scalar metadata table for native Go type, proto type, proto Go type, and RPC conversion functions. Update that table instead of scattering scalar special cases.
- `uuid` maps to `uuid.UUID` in native Go and string in protobuf.
- `decimal` maps to string.
- Generated transport output includes native Go code plus protobuf, gRPC, grpc-gateway, gateway config, and Swagger artifacts.

## Verification

- Prefer focused package-level or single-test runs while iterating.
- Run project-local formatters after non-trivial Go changes.
- Run the narrowest meaningful test or build before handing off.
- Pair generator changes with parser/contract/generator tests and `task generate`.
- If a repository lacks documented automation, fall back to `go test ./...` or `go build ./...` inside that repository.

## DSL Ownership

- Use [Final Orq v1 DSL](./orq-v1-dsl.md) when editing `.orq` examples, generated-contract docs, parser validation notes, or agent-facing instructions.
- Documentation should describe the final v1 flow surface with `start`, `call`, `task`, `wait`, `choose`, `fork`, `join`, `race`, `repeat`, and `end`.
- Keep legacy syntax references only when they are explicitly labeled as legacy compatibility notes.
