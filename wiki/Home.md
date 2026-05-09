# OrqFlow Technical Wiki

This wiki contains only technical documentation for building, running, changing, and integrating OrqFlow.

## Pages

- [Getting Started](./getting-started.md)
- [Monorepo Structure](./monorepo.md)
- [Commands](./commands.md)
- [Configuration](./configuration.md)
- [Contract DSL](./contract-dsl.md)
- [Runtime API](./api.md)
- [Modeler](./modeler.md)
- [Examples](./examples.md)

## Source Of Truth

- Commands: root `Taskfile.yml`.
- Example workflow: `examples/orders-mini/workflow.orq`.
- Active runtime workflow: deployed by `orqflow deploy` or `POST /api/v1/deployments`.
- Runtime config: root `.env`, ignored by git.
