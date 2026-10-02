import {
  act,
  cleanup,
  fireEvent,
  render,
  renderHook,
  screen,
} from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { ThemeProvider, useTheme } from "./theme-provider";
import { ThemeToggle } from "./theme-toggle";
import { TooltipProvider } from "./ui/tooltip";

afterEach(() => {
  cleanup();
  localStorage.clear();
  vi.unstubAllGlobals();
});
function media(initial: boolean) {
  let dark = initial;
  const listeners = new Set<() => void>();
  const query = {
    get matches() {
      return dark;
    },
    addEventListener: (_: string, callback: () => void) =>
      listeners.add(callback),
    removeEventListener: (_: string, callback: () => void) =>
      listeners.delete(callback),
  };
  vi.stubGlobal("matchMedia", () => query);
  return (value: boolean) => {
    dark = value;
    listeners.forEach((listener) => listener());
  };
}
describe("theme", () => {
  it("tracks system changes then respects an explicit user theme", () => {
    const setDark = media(false);
    const { result } = renderHook(useTheme, { wrapper: ThemeProvider });
    expect(result.current.resolvedTheme).toBe("light");
    act(() => setDark(true));
    expect(result.current.resolvedTheme).toBe("dark");
    expect(document.documentElement.classList.contains("dark")).toBe(true);
    act(() => result.current.setTheme("light"));
    expect(localStorage.getItem("orqflow-theme")).toBe("light");
    act(() => setDark(true));
    expect(result.current.resolvedTheme).toBe("light");
    act(() => result.current.toggleTheme());
    expect(result.current.theme).toBe("dark");
    act(() => result.current.toggleTheme());
    expect(result.current.theme).toBe("light");
  });
  it("initializes from persisted dark theme and switches using the accessible button", () => {
    media(false);
    localStorage.setItem("orqflow-theme", "dark");
    render(
      <ThemeProvider>
        <TooltipProvider>
          <ThemeToggle />
        </TooltipProvider>
      </ThemeProvider>,
    );
    fireEvent.click(
      screen.getByRole("button", { name: "Switch to light theme" }),
    );
    expect(
      screen.getByRole("button", { name: "Switch to dark theme" }),
    ).toBeTruthy();
  });
  it("rejects use outside a provider", () => {
    expect(() => renderHook(useTheme)).toThrow(
      "useTheme must be used within ThemeProvider",
    );
  });
});
