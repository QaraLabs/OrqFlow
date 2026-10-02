import { configure } from "@testing-library/react";

configure({ asyncUtilTimeout: 5000 });

// jsdom omits the browser layout and pointer APIs used by Radix and React Flow.
Object.defineProperties(Element.prototype, {
  hasPointerCapture: { configurable: true, writable: true, value: () => false },
  setPointerCapture: { configurable: true, writable: true, value: () => {} },
  releasePointerCapture: {
    configurable: true,
    writable: true,
    value: () => {},
  },
  scrollIntoView: { configurable: true, writable: true, value: () => {} },
});
globalThis.ResizeObserver = class {
  observe() {}
  unobserve() {}
  disconnect() {}
};

Object.defineProperty(window, "scrollTo", {
  configurable: true,
  writable: true,
  value: () => {},
});
