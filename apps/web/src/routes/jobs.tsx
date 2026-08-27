import { createFileRoute } from "@tanstack/react-router";

import { JobsPage } from "./-components/console-page";

export const Route = createFileRoute("/jobs")({
  component: JobsPage,
});
