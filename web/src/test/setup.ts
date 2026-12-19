import "@testing-library/jest-dom/vitest";
import { afterAll, afterEach, beforeAll } from "vitest";

import { server } from "./msw/server";

/** Radix Tooltip / Popper uses ResizeObserver (not in jsdom). */
class ResizeObserverStub {
  observe(): void {}
  unobserve(): void {}
  disconnect(): void {}
}

globalThis.ResizeObserver = ResizeObserverStub;

const originalGetBoundingClientRect =
  Element.prototype.getBoundingClientRect;

const LAYOUT_SIZE_FALLBACK = { width: 400, height: 225 } as const;
const LAYOUT_SIZE_PROPS = [
  "clientWidth",
  "clientHeight",
  "offsetWidth",
  "offsetHeight",
] as const;

type LayoutSizeProp = (typeof LAYOUT_SIZE_PROPS)[number];

const originalLayoutSizeDescriptors = new Map<
  LayoutSizeProp,
  PropertyDescriptor | undefined
>();

function layoutSizeFallback(prop: LayoutSizeProp): number {
  return prop.endsWith("Width")
    ? LAYOUT_SIZE_FALLBACK.width
    : LAYOUT_SIZE_FALLBACK.height;
}

/**
 * happy-dom often reports 0×0; Recharts ResponsiveContainer then logs to stderr.
 * Keep real sizes when the layout already has a positive value.
 */
beforeAll(() => {
  Element.prototype.getBoundingClientRect = function (
    this: Element,
  ): DOMRect {
    const r = originalGetBoundingClientRect.call(this);
    if (r.width > 0 && r.height > 0) {
      return r;
    }
    return new DOMRect(
      r.x,
      r.y,
      LAYOUT_SIZE_FALLBACK.width,
      LAYOUT_SIZE_FALLBACK.height,
    );
  };

  for (const prop of LAYOUT_SIZE_PROPS) {
    const descriptor =
      Object.getOwnPropertyDescriptor(HTMLElement.prototype, prop) ??
      Object.getOwnPropertyDescriptor(Element.prototype, prop);
    originalLayoutSizeDescriptors.set(prop, descriptor);
    Object.defineProperty(HTMLElement.prototype, prop, {
      configurable: true,
      get(this: HTMLElement): number {
        const value = descriptor?.get ? descriptor.get.call(this) : 0;
        return typeof value === "number" && value > 0
          ? value
          : layoutSizeFallback(prop);
      },
    });
  }

  server.listen({ onUnhandledRequest: "error" });
});
afterEach(() => {
  server.resetHandlers();
});
afterAll(() => {
  Element.prototype.getBoundingClientRect = originalGetBoundingClientRect;
  for (const prop of LAYOUT_SIZE_PROPS) {
    const descriptor = originalLayoutSizeDescriptors.get(prop);
    if (descriptor) {
      Object.defineProperty(HTMLElement.prototype, prop, descriptor);
    } else {
      Reflect.deleteProperty(HTMLElement.prototype, prop);
    }
  }
  server.close();
});
