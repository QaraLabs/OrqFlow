import { createFileRoute } from "@tanstack/react-router";

import { ConsolePage } from "./-components/console-page";

export const Route = createFileRoute("/")({
  component: ConsolePage,
});
