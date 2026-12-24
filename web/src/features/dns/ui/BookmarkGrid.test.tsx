import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  act,
  cleanup,
  fireEvent,
  render as rtlRender,
  screen,
  waitFor,
} from "@testing-library/react";
import { http, HttpResponse } from "msw/http";
import type { ReactElement, ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { server } from "@/test/msw/server";
import type { Fqdn } from "../domain/dns.types";
import { rasterizeSvg } from "../infrastructure/svgRaster";
import { BookmarkGrid } from "./BookmarkGrid";

// happy-dom has no canvas; only the drawing step is replaced.
vi.mock("../infrastructure/svgRaster", () => ({ rasterizeSvg: vi.fn() }));

const DARK_PIXELS = new Uint8ClampedArray([0x1b, 0x1f, 0x23, 255]);
const BRIGHT_PIXELS = new Uint8ClampedArray([0xf0, 0x5a, 0x28, 255]);
const CDN = "https://cdn.jsdelivr.net/gh/selfhst/icons@main";

function render(ui: ReactElement) {
  const client = new QueryClient();
  return rtlRender(ui, {
    wrapper: ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={client}>{children}</QueryClientProvider>
    ),
  });
}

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

const github: Fqdn = {
  ...grafana,
  name: "github.example.com",
  description: "GitHub",
  bookmark: {
    ...grafana.bookmark!,
    icon: "github",
    url: "https://github.example.com/",
  },
};

/** Serves the standard GitHub SVG and returns the request counter. */
function serveGithubSvg() {
  const onRequest = vi.fn();
  server.use(
    http.get(`${CDN}/svg/github.svg`, () => {
      onRequest();
      return HttpResponse.text("<svg/>");
    }),
  );
  return onRequest;
}

const queryIcon = () => screen.queryByRole("img", { name: /github icon/i });

async function expectIcon(path: string, timeout?: number) {
  await waitFor(
    () => expect(queryIcon()).toHaveAttribute("src", `${CDN}/${path}`),
    { timeout },
  );
}

function setDark(dark: boolean) {
  document.documentElement.classList.toggle("dark", dark);
}

beforeEach(() => {
  vi.mocked(rasterizeSvg).mockReset().mockResolvedValue(DARK_PIXELS);
});

afterEach(() => {
  cleanup();
  document.documentElement.classList.remove("dark");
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

  it.each([
    ["swaps a dark icon for light ink", DARK_PIXELS, "svg/github-light.svg"],
    ["keeps a readable icon", BRIGHT_PIXELS, "svg/github.svg"],
  ])("on dark, hides then %s", async (_name, pixels, path) => {
    setDark(true);
    serveGithubSvg();
    vi.mocked(rasterizeSvg).mockResolvedValue(pixels);
    render(<BookmarkGrid fqdns={[github]} />);
    expect(queryIcon()).toBeNull();
    await expectIcon(path);
  });

  it("remembers a missing light variant when a tile remounts", async () => {
    setDark(true);
    serveGithubSvg();
    const { rerender } = render(<BookmarkGrid fqdns={[github]} />);
    await expectIcon("svg/github-light.svg");
    fireEvent.error(queryIcon()!);
    await expectIcon("svg/github.svg");
    rerender(<BookmarkGrid fqdns={[]} />);
    rerender(<BookmarkGrid fqdns={[github]} />);
    expect(queryIcon()).toHaveAttribute("src", `${CDN}/svg/github.svg`);
  });

  it("does not inspect an icon again after a failure when a tile remounts", async () => {
    setDark(true);
    const onRequest = serveGithubSvg();
    vi.mocked(rasterizeSvg).mockRejectedValue(new Error("no canvas"));
    const { rerender } = render(<BookmarkGrid fqdns={[github]} />);
    await expectIcon("svg/github.svg");
    rerender(<BookmarkGrid fqdns={[]} />);
    rerender(<BookmarkGrid fqdns={[github]} />);
    expect(queryIcon()).toHaveAttribute("src", `${CDN}/svg/github.svg`);
    expect(onRequest).toHaveBeenCalledTimes(1);
  });

  it("falls back from a missing light variant to svg, png, then generic", async () => {
    setDark(true);
    serveGithubSvg();
    render(<BookmarkGrid fqdns={[github]} />);
    await expectIcon("svg/github-light.svg");
    fireEvent.error(queryIcon()!);
    await expectIcon("svg/github.svg");
    fireEvent.error(queryIcon()!);
    await expectIcon("png/github.png");
    fireEvent.error(queryIcon()!);
    expect(screen.getByLabelText("Generic bookmark icon")).toBeInTheDocument();
  });

  it.each([
    ["the request fails", () => HttpResponse.error()],
    ["the SVG is missing", () => new HttpResponse(null, { status: 404 })],
  ])("keeps the standard icon when %s", async (_name, respond) => {
    setDark(true);
    server.use(http.get(`${CDN}/svg/github.svg`, respond));
    render(<BookmarkGrid fqdns={[github]} />);
    await expectIcon("svg/github.svg");
    expect(rasterizeSvg).not.toHaveBeenCalled();
  });

  it("keeps the standard icon when the SVG cannot be drawn", async () => {
    setDark(true);
    serveGithubSvg();
    vi.mocked(rasterizeSvg).mockRejectedValue(new Error("no canvas"));
    render(<BookmarkGrid fqdns={[github]} />);
    await expectIcon("svg/github.svg");
  });

  it("stops waiting for a CDN that never answers", async () => {
    setDark(true);
    server.use(
      http.get(`${CDN}/svg/github.svg`, () => new Promise<never>(() => {})),
    );
    render(<BookmarkGrid fqdns={[github]} />);
    await expectIcon("svg/github.svg", 4_500);
  });

  it("follows theme changes without inspecting the icon again", async () => {
    const onRequest = serveGithubSvg();
    render(<BookmarkGrid fqdns={[github]} />);
    await expectIcon("svg/github.svg");
    act(() => setDark(true));
    await expectIcon("svg/github-light.svg");
    act(() => setDark(false));
    await expectIcon("svg/github.svg");
    act(() => setDark(true));
    await expectIcon("svg/github-light.svg");
    expect(onRequest).toHaveBeenCalledTimes(1);
  });

  it("inspects an icon shared by several tiles once", async () => {
    setDark(true);
    const onRequest = serveGithubSvg();
    render(
      <BookmarkGrid fqdns={[github, { ...github, name: "gh.example.com" }]} />,
    );
    await waitFor(() => {
      expect(screen.getAllByRole("img", { name: /github icon/i })).toHaveLength(2);
    });
    expect(onRequest).toHaveBeenCalledTimes(1);
  });

  it("neither inspects nor swaps the icon on a light theme", async () => {
    const onRequest = serveGithubSvg();
    render(<BookmarkGrid fqdns={[github]} />);
    await act(() => new Promise((resolve) => setTimeout(resolve, 50)));
    expect(onRequest).not.toHaveBeenCalled();
    await expectIcon("svg/github.svg");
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
