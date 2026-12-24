import { useSyncExternalStore } from "react";

function subscribe(onStoreChange: () => void): () => void {
  const observer = new MutationObserver(onStoreChange);
  observer.observe(document.documentElement, {
    attributes: true,
    attributeFilter: ["class"],
  });
  return () => observer.disconnect();
}

function getSnapshot(): boolean {
  return document.documentElement.classList.contains("dark");
}

/**
 * Whether the dark theme is applied right now. Unlike `useTheme().mode`, this
 * resolves "system" and follows changes made by any component.
 */
export function useDarkTheme(): boolean {
  return useSyncExternalStore(subscribe, getSnapshot, () => false);
}
