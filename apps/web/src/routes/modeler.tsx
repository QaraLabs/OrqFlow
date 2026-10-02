import { createFileRoute } from "@tanstack/react-router";

import { ModelerPage } from "./-components/modeler/modeler-page";

export const Route = createFileRoute("/modeler")({
  component: ModelerPage,
});
