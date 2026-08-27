---
name: shadcn
description: Use and maintain the local shadcn/ui primitives in apps/web; add components only when existing primitives cannot cover the UI.
---

# shadcn/ui in OrqFlow

The web app uses the New York style with aliases from
`apps/web/components.json`: `@/components` and `@/lib/utils`. Existing
primitives live in `apps/web/src/components/ui/`; compose them before writing
custom button, card, dialog, field, or status markup.

## Project rules

- Prefer the installed primitives (`Alert`, `Badge`, `Button`, `Card`, `Field`,
  `Input`, `Select`, `Tabs`, `Table`, `Skeleton`, and related local files).
- Use semantic tokens and `cn()` for conditional classes. Keep custom classes
  focused on layout; do not replace primitive variants with raw colors.
- Keep form labels and validation on the local `Field` primitives, including
  `aria-invalid` on invalid controls.
- Preserve dialog/sheet titles and keyboard access. Use `Separator`, `Skeleton`,
  and `Badge` rather than one-off styled elements when they fit.
- If a component is genuinely missing, inspect the project config first and use
  the package runner declared in the root `package.json` (`pnpm dlx shadcn@latest`).
  Review the generated diff before accepting it; do not install a registry or
  dependency speculatively.

Do not assume components that are absent from `apps/web/src/components/ui/`
(`Empty`, `Spinner`, `ToggleGroup`, `InputGroup`, etc.) exist locally.
