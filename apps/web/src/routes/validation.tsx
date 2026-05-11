import { createFileRoute } from "@tanstack/react-router";

import { ValidationPage } from "./-components/console-page";

export const Route = createFileRoute("/validation")({
  component: ValidationPage,
});
