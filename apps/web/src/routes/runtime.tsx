import { createFileRoute } from "@tanstack/react-router";

import { RuntimePage } from "./-components/console-page";

export const Route = createFileRoute("/runtime")({
  component: RuntimePage,
});
