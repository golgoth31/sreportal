import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { StrictMode } from "react";
import { createRoot } from "react-dom/client";
import { RouterProvider } from "react-router";

import "./index.css";
import { DEFAULT_REFETCH_INTERVAL_MS } from "./lib/queryDefaults";
import { applyUiMode, resolveUiMode } from "./lib/uiMode";
import { router } from "./router";

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      retry: 2,
      staleTime: 10_000,
      refetchInterval: DEFAULT_REFETCH_INTERVAL_MS,
    },
  },
});

const rootEl = document.getElementById("root");
if (!rootEl) throw new Error("Root element #root not found");

async function bootstrap() {
  applyUiMode(resolveUiMode());
  if (import.meta.env.VITE_MOCK === "1") {
    const { startBrowserMocks } = await import("./dev/browserMock");
    await startBrowserMocks();
  }
  createRoot(rootEl!).render(
    <StrictMode>
      <QueryClientProvider client={queryClient}>
        <RouterProvider router={router} />
      </QueryClientProvider>
    </StrictMode>,
  );
}

void bootstrap();
