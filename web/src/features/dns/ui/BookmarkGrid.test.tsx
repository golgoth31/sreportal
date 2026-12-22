import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it } from "vitest";

import type { Fqdn } from "../domain/dns.types";
import { BookmarkGrid } from "./BookmarkGrid";

const grafana: Fqdn = {
  name: "grafana.example.com",
  source: "external-dns",
  groups: ["Observability"],
  description: "Grafana",
  recordType: "A",
  targets: ["10.0.0.1"],
  dnsResourceName: "dns",
  dnsResourceNamespace: "default",
  syncStatus: "sync",
  portals: ["main"],
  bookmark: {
    scheme: "https",
    port: 0,
    path: "/",
    icon: "grafana",
    url: "https://grafana.example.com/",
  },
};

afterEach(() => {
  cleanup();
});

describe("BookmarkGrid", () => {
  it("renders nothing when there are no bookmarks", () => {
    const { container } = render(<BookmarkGrid fqdns={[]} />);
    expect(container).toBeEmptyDOMElement();
  });

  it("renders a compact tile linking to the bookmark URL", () => {
    render(<BookmarkGrid fqdns={[grafana]} />);
    const link = screen.getByRole("link", { name: /grafana/i });
    expect(link).toHaveAttribute("href", "https://grafana.example.com/");
    expect(screen.getByText("Grafana")).toBeInTheDocument();
    expect(screen.getByText("grafana.example.com")).toBeInTheDocument();
  });

  it("tries svg, then png, then the generic icon", () => {
    render(<BookmarkGrid fqdns={[grafana]} />);
    const img = screen.getByRole("img", { name: /grafana icon/i });
    expect(img.getAttribute("src")).toMatch(/\/svg\/grafana\.svg$/);

    fireEvent.error(img);
    const png = screen.getByRole("img", { name: /grafana icon/i });
    expect(png.getAttribute("src")).toMatch(/\/png\/grafana\.png$/);

    fireEvent.error(png);
    expect(screen.queryByRole("img", { name: /grafana icon/i })).toBeNull();
    expect(screen.getByLabelText("Generic bookmark icon")).toBeInTheDocument();
  });

  it("shows the generic icon immediately when no icon is set", () => {
    render(
      <BookmarkGrid
        fqdns={[{ ...grafana, bookmark: { ...grafana.bookmark!, icon: "" } }]}
      />,
    );
    expect(screen.queryByRole("img", { name: /grafana icon/i })).toBeNull();
    expect(screen.getByLabelText("Generic bookmark icon")).toBeInTheDocument();
  });

  it("shows the path in the host label when it is not /", () => {
    render(
      <BookmarkGrid
        fqdns={[
          {
            ...grafana,
            bookmark: {
              ...grafana.bookmark!,
              path: "/login",
              url: "https://grafana.example.com/login",
            },
          },
        ]}
      />,
    );
    expect(screen.getByText("grafana.example.com/login")).toBeInTheDocument();
  });

  it("renders the sync dot only when a sync status is known", () => {
    const { container, rerender } = render(<BookmarkGrid fqdns={[grafana]} />);
    expect(container.querySelector("span[aria-hidden='true']")).not.toBeNull();
    rerender(<BookmarkGrid fqdns={[{ ...grafana, syncStatus: "" }]} />);
    expect(container.querySelector("span[aria-hidden='true']")).toBeNull();
  });

  it("never renders a non-http(s) bookmark URL", () => {
    render(
      <BookmarkGrid
        fqdns={[
          {
            ...grafana,
            bookmark: { ...grafana.bookmark!, url: "javascript:alert(1)" },
          },
        ]}
      />,
    );
    expect(screen.getByRole("link", { name: /grafana/i })).toHaveAttribute(
      "href",
      "https://grafana.example.com",
    );
  });
});
