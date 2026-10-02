import "../../../test/dom";
import { cleanup, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it } from "vitest";

import { BaseNodeFooter } from "../base-node";
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
} from "./card";
import {
  Select,
  SelectContent,
  SelectGroup,
  SelectItem,
  SelectLabel,
  SelectSeparator,
  SelectTrigger,
  SelectValue,
} from "./select";
import { Skeleton } from "./skeleton";
import {
  Table,
  TableBody,
  TableCaption,
  TableCell,
  TableFooter,
  TableHead,
  TableHeader,
  TableRow,
} from "./table";

afterEach(cleanup);
describe("local UI composition contracts", () => {
  it("preserves semantic content, composed slots and caller accessibility attributes", () => {
    render(
      <Card aria-label="Workflow summary">
        <CardHeader>
          <CardTitle>Workflow</CardTitle>
          <CardDescription>Published snapshot</CardDescription>
          <CardAction>
            <button>Refresh</button>
          </CardAction>
        </CardHeader>
        <CardContent>
          <Skeleton aria-label="Loading workflow" />
        </CardContent>
        <CardFooter>Revision 2</CardFooter>
      </Card>,
    );
    expect(
      screen.getByLabelText("Workflow summary").getAttribute("data-slot"),
    ).toBe("card");
    expect(
      screen.getByText("Published snapshot").getAttribute("data-slot"),
    ).toBe("card-description");
    expect(screen.getByText("Revision 2").getAttribute("data-slot")).toBe(
      "card-footer",
    );
    expect(screen.getByRole("button", { name: "Refresh" })).toBeTruthy();
    expect(screen.getByLabelText("Loading workflow").className).toContain(
      "animate-pulse",
    );
  });
  it("supports accessible queue tables with totals and captions", () => {
    render(
      <Table>
        <TableCaption>Queue by topic</TableCaption>
        <TableHeader>
          <TableRow>
            <TableHead>Topic</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          <TableRow>
            <TableCell>approval</TableCell>
          </TableRow>
        </TableBody>
        <TableFooter>
          <TableRow>
            <TableCell>1 job</TableCell>
          </TableRow>
        </TableFooter>
      </Table>,
    );
    expect(screen.getByRole("table", { name: "Queue by topic" })).toBeTruthy();
    expect(
      screen.getByText("1 job").closest("tfoot")?.getAttribute("data-slot"),
    ).toBe("table-footer");
  });
  it("supports version-option groups and separators while retaining the selected value", async () => {
    const user = userEvent.setup();
    render(
      <Select defaultValue="active">
        <SelectTrigger aria-label="Version">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          <SelectGroup>
            <SelectLabel>Published</SelectLabel>
            <SelectItem value="active">Active</SelectItem>
          </SelectGroup>
          <SelectSeparator />
          <SelectGroup>
            <SelectLabel>History</SelectLabel>
            <SelectItem value="previous">Previous</SelectItem>
          </SelectGroup>
        </SelectContent>
      </Select>,
    );
    await user.click(screen.getByRole("combobox", { name: "Version" }));
    expect(screen.getByText("Published")).toBeTruthy();
    await user.click(screen.getByRole("option", { name: "Previous" }));
    expect(screen.getByRole("combobox", { name: "Version" }).textContent).toBe(
      "Previous",
    );
  });
  it("forwards custom node footer content and layout classes", () => {
    render(
      <BaseNodeFooter aria-label="Node actions" className="custom-layout">
        Complete
      </BaseNodeFooter>,
    );
    expect(screen.getByLabelText("Node actions").textContent).toBe("Complete");
    expect(screen.getByLabelText("Node actions").className).toContain(
      "custom-layout",
    );
  });
});
