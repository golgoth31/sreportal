import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { delay } from "msw";
import { http, HttpResponse } from "msw/http";
import { MemoryRouter, Route, Routes } from "react-router";
import { afterEach, describe, expect, it } from "vitest";

import { TooltipProvider } from "@/components/ui/tooltip";
import {
  listFqdnsResponseJson,
  sampleFqdn,
} from "@/test/msw/connectJson";
import { grpcWebResponse, listFqdnsPath } from "@/test/msw/handlers";
import { server } from "@/test/msw/server";
import { LinksPage } from "./LinksPage";

function renderLinks() {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={queryClient}>
      <TooltipProvider>
        <MemoryRouter initialEntries={["/main/links"]}>
          <Routes>
            <Route path="/:portalName/links" element={<LinksPage />} />
          </Routes>
        </MemoryRouter>
      </TooltipProvider>
    </QueryClientProvider>,
  );
}

afterEach(() => {
  cleanup();
});

describe("LinksPage bookmarks", () => {
  it("shows bookmark cards above the DNS table", async () => {
    server.use(
      http.post(listFqdnsPath, () =>
        grpcWebResponse(
          listFqdnsResponseJson([
            sampleFqdn({
              name: "grafana.example.com",
              groups: ["Observability"],
              description: "Grafana",
              bookmark: {
                scheme: "https",
                port: 0,
                path: "/",
                icon: "grafana",
                url: "https://grafana.example.com/",
              },
            }),
            sampleFqdn({
              name: "api.example.com",
              groups: ["Observability"],
            }),
          ]),
        ),
      ),
    );

    renderLinks();

    await waitFor(() => {
      expect(screen.getByRole("heading", { name: /bookmarks/i })).toBeInTheDocument();
    });
    expect(
      screen.getByRole("link", { name: /grafana grafana\.example\.com/i }),
    ).toHaveAttribute("href", "https://grafana.example.com/");
    expect(screen.getAllByRole("link", { name: /api\.example\.com/i }).length).toBeGreaterThan(0);
  });

  it("hides bookmark cards when the search filter matches none of them", async () => {
    const user = userEvent.setup();
    server.use(
      http.post(listFqdnsPath, () =>
        grpcWebResponse(
          listFqdnsResponseJson([
            sampleFqdn({
              name: "grafana.example.com",
              groups: ["Observability"],
              description: "Grafana",
              bookmark: {
                scheme: "https",
                port: 0,
                path: "/",
                icon: "grafana",
                url: "https://grafana.example.com/",
              },
            }),
            sampleFqdn({
              name: "api.example.com",
              groups: ["Observability"],
            }),
          ]),
        ),
      ),
    );

    renderLinks();

    await waitFor(() => {
      expect(screen.getByRole("heading", { name: /bookmarks/i })).toBeInTheDocument();
    });

    await user.type(screen.getByLabelText("Search FQDNs"), "api");

    await waitFor(() => {
      expect(screen.queryByRole("heading", { name: /bookmarks/i })).not.toBeInTheDocument();
    });
    expect(screen.getByRole("link", { name: /api\.example\.com/i })).toBeInTheDocument();
  });

  it("renders bookmark cards only once loading is done", async () => {
    server.use(
      http.post(listFqdnsPath, async () => {
        await delay(100);
        return grpcWebResponse(
          listFqdnsResponseJson([
            sampleFqdn({
              name: "grafana.example.com",
              groups: ["Observability"],
              bookmark: {
                scheme: "https",
                port: 0,
                path: "/",
                icon: "grafana",
                url: "https://grafana.example.com/",
              },
            }),
          ]),
        );
      }),
    );

    renderLinks();

    expect(screen.queryByRole("heading", { name: /bookmarks/i })).not.toBeInTheDocument();
    await waitFor(() => {
      expect(screen.getByRole("heading", { name: /bookmarks/i })).toBeInTheDocument();
    });
  });

  it("shows the error and no bookmark cards when loading fails", async () => {
    server.use(
      http.post(listFqdnsPath, () => new HttpResponse(null, { status: 500 })),
    );

    renderLinks();

    await waitFor(() => {
      expect(screen.getByText("Failed to load FQDNs")).toBeInTheDocument();
    });
    expect(screen.queryByRole("heading", { name: /bookmarks/i })).not.toBeInTheDocument();
  });
});
