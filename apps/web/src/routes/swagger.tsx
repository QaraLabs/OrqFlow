import { createFileRoute } from "@tanstack/react-router";

import { SwaggerPage } from "./-components/swagger-page";

export const Route = createFileRoute("/swagger")({
  validateSearch: (search: Record<string, unknown>): SwaggerSearch => {
    const workflowId =
      typeof search.workflowId === "string" ? search.workflowId : undefined;
    return { workflowId };
  },
  component: SwaggerRoute,
});

type SwaggerSearch = { workflowId?: string };

function SwaggerRoute() {
  const search = Route.useSearch();
  const navigate = Route.useNavigate();

  return (
    <SwaggerPage
      workflowId={search.workflowId}
      onWorkflowChange={(workflowId) =>
        void navigate({ search: { workflowId } })
      }
    />
  );
}
