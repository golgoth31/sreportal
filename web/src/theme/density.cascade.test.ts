import { afterEach, describe, expect, it } from "vitest";

import "../index.css";

// The density overrides must beat Tailwind utilities on the same element.
describe("density overrides", () => {
  afterEach(() => {
    document.body.innerHTML = "";
  });

  it("beats utility classes on the header and page title", () => {
    document.body.innerHTML =
      '<header class="h-12 bg-background"></header>' +
      '<h1 class="font-display text-3xl tracking-tight">Links</h1>';

    const header = getComputedStyle(document.querySelector("header")!);
    const title = getComputedStyle(document.querySelector("h1")!);

    expect(header.height).toBe("44px");
    expect(title.fontSize).toBe("20px");
  });

  it("beats utility classes on table cells", () => {
    document.body.innerHTML =
      '<table data-slot="table" class="text-sm"><tbody><tr>' +
      '<td class="py-1">x</td></tr></tbody></table>';

    expect(getComputedStyle(document.querySelector("table")!).fontSize).toBe("13px");
    expect(getComputedStyle(document.querySelector("td")!).paddingTop).toBe("0px");
  });
});
