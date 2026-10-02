---
name: tanstack-router
description: Use TanStack Router for OrqFlow web routes, generated route trees, typed navigation, and route context.
---

# TanStack Router in OrqFlow

Routes live under `apps/web/src/routes/` and use `createFileRoute`. The route
tree is generated as `apps/web/src/routeTree.gen.ts`; update source route files
and run the repository generator rather than hand-editing the generated tree.

## Project rules

- Keep route files thin: compose route-local components from `-components/`.
- Preserve the root `RouterContext` contract: the router receives the shared
  TanStack `QueryClient` from `main.tsx`.
- Use typed `Link`, `useNavigate`, and route search/params APIs. Do not build
  paths by string concatenation when a route helper can express them.
- Put server-state loading in TanStack Query hooks. Use route loaders only for
  data required to establish navigation, and pass the abort signal through.
- When changing routes, run the narrow web type-check/test and regenerate the
  route tree if the repository task does not do it automatically.

Current user-facing routes are `/`, `/jobs`, `/swagger`, and `/modeler`.
Treat removed routes as dead code and remove their links, tests, and API hooks
in the same change.
