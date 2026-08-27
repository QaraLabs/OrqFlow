---
name: tanstack-query
description: Use TanStack Query in OrqFlow web code for API server state, polling, mutations, and cache invalidation.
---

# TanStack Query in OrqFlow

Use the existing `QueryClient` from `apps/web/src/main.tsx`; do not create a
second client. API query and mutation hooks belong in `apps/web/src/lib/api/`
and should reuse `apps/web/src/lib/api/client.ts`.

## Project rules

- Keep query keys stable and scoped by resource. Reuse existing query option
  helpers in `lib/api/operator.ts` and `lib/api/modeler.ts` when the resource
  already exists.
- Query functions must accept and forward TanStack's `signal` to the API client
  so route changes and polling can cancel requests.
- Use `enabled` for missing route/selection inputs; do not issue requests with
  empty IDs.
- After mutations, update known data with `setQueryData` and invalidate affected
  list/status queries. Preserve workflow commit pinning; never replace a
  selected snapshot with a newer one implicitly.
- Keep polling limited to runtime/request state. Stop or disable it when the
  relevant route or selection is inactive.
- Show loading and API errors with local shadcn primitives; do not silently
  catch failed requests.

Before adding a dependency or cache abstraction, check the existing API hooks
and query client first.
