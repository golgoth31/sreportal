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

  it("falls back to the generic icon when the image fails", () => {
    render(<BookmarkGrid fqdns={[grafana]} />);
    fireEvent.error(screen.getByRole("img", { name: /grafana icon/i }));
    const png = screen.queryByRole("img", { name: /grafana icon/i });
    if (png) {
      fireEvent.error(png);
    }
    expect(screen.getByLabelText("Generic bookmark icon")).toBeInTheDocument();
  });
});
