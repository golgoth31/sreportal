import { GlobeIcon } from "lucide-react";
import { useState } from "react";

import { useDarkTheme } from "@/hooks/useDarkTheme";
import { cn } from "@/lib/utils";
import {
  bookmarkIconUrl,
  bookmarkTitle,
  fqdnHref,
  hasSyncStatus,
  isSynced,
  type Bookmark,
  type Fqdn,
} from "../domain/dns.types";
import { useIconNeedsLightInk } from "../hooks/useIconNeedsLightInk";
import { syncDotClass } from "./syncDot";

interface BookmarkGridProps {
  fqdns: readonly Fqdn[];
}

export function BookmarkGrid({ fqdns }: BookmarkGridProps) {
  if (fqdns.length === 0) {
    return null;
  }

  return (
    <section aria-labelledby="dns-bookmarks-heading" className="space-y-3">
      <h2
        id="dns-bookmarks-heading"
        className="text-[10px] font-mono uppercase tracking-[0.18em] text-muted-foreground"
      >
        Bookmarks
      </h2>
      <div className="grid gap-3 grid-cols-2 sm:grid-cols-4 lg:grid-cols-6">
        {fqdns.map((fqdn) =>
          fqdn.bookmark ? (
            <BookmarkTile
              key={fqdn.name}
              fqdn={fqdn}
              bookmark={fqdn.bookmark}
            />
          ) : null,
        )}
      </div>
    </section>
  );
}

function BookmarkTile({ fqdn, bookmark }: { fqdn: Fqdn; bookmark: Bookmark }) {
  const title = bookmarkTitle(fqdn);
  const hostLabel =
    bookmark.path && bookmark.path !== "/"
      ? `${fqdn.name}${bookmark.path}`
      : fqdn.name;

  return (
    <a
      href={fqdnHref(fqdn)}
      target="_blank"
      rel="noopener noreferrer"
      aria-label={`${title} ${fqdn.name}`}
      className="surface surface-interactive flex flex-col items-center gap-2 px-3 py-3 text-center"
    >
      <span className="relative">
        <BookmarkIcon key={bookmark.icon} icon={bookmark.icon} title={title} />
        {hasSyncStatus(fqdn.syncStatus) ? (
          <span
            aria-hidden="true"
            className={cn(
              "absolute -right-1 -top-1 size-2 rounded-full",
              syncDotClass(isSynced(fqdn.syncStatus)),
            )}
          />
        ) : null}
      </span>
      <span className="min-w-0 w-full">
        <span className="block truncate text-sm font-medium tracking-tight">
          {title}
        </span>
        <span className="block truncate font-mono text-[11px] text-muted-foreground">
          {hostLabel}
        </span>
      </span>
    </a>
  );
}

function BookmarkIcon({ icon, title }: { icon: string; title: string }) {
  const dark = useDarkTheme();
  const [format, setFormat] = useState<"svg" | "png" | "fallback">(
    icon ? "svg" : "fallback",
  );
  const [lightMissing, setLightMissing] = useState(false);
  const inspect = dark && format === "svg" && !lightMissing;
  const { data: needsLightInk, isPending } = useIconNeedsLightInk(icon, inspect);
  const lightInk = inspect && needsLightInk === true;

  if (format === "fallback") {
    return (
      <span
        aria-label="Generic bookmark icon"
        className="flex size-8 items-center justify-center text-muted-foreground"
      >
        <GlobeIcon className="size-7" />
      </span>
    );
  }

  if (inspect && isPending) {
    return <span aria-hidden="true" className="block size-8" />;
  }

  return (
    <img
      src={bookmarkIconUrl(icon, format, lightInk ? "light" : undefined)}
      alt={`${title} icon`}
      width={32}
      height={32}
      className="size-8 object-contain"
      onError={() => {
        if (lightInk) {
          setLightMissing(true);
          return;
        }
        setFormat(format === "svg" ? "png" : "fallback");
      }}
    />
  );
}
