import { GlobeIcon } from "lucide-react";
import { useState } from "react";

import { cn } from "@/lib/utils";
import {
  bookmarkIconUrl,
  bookmarkTitle,
  hasSyncStatus,
  isSynced,
  type Fqdn,
} from "../domain/dns.types";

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
        {fqdns.map((fqdn) => (
          <BookmarkTile key={fqdn.name} fqdn={fqdn} />
        ))}
      </div>
    </section>
  );
}

function BookmarkTile({ fqdn }: { fqdn: Fqdn }) {
  const bookmark = fqdn.bookmark;
  if (!bookmark) {
    return null;
  }

  const title = bookmarkTitle(fqdn);
  const hostLabel =
    bookmark.path && bookmark.path !== "/"
      ? `${fqdn.name}${bookmark.path}`
      : fqdn.name;
  const synced = isSynced(fqdn.syncStatus);

  return (
    <a
      href={bookmark.url}
      target="_blank"
      rel="noopener noreferrer"
      aria-label={`${title} ${fqdn.name}`}
      className="surface surface-interactive flex flex-col items-center gap-2 px-3 py-3 text-center"
    >
      <span className="relative">
        <BookmarkIcon icon={bookmark.icon} title={title} />
        {hasSyncStatus(fqdn.syncStatus) ? (
          <span
            aria-hidden="true"
            className={cn(
              "absolute -right-1 -top-1 size-2 rounded-full",
              synced
                ? "bg-emerald-500 shadow-[0_0_6px_oklch(0.7_0.18_152/0.6)]"
                : "bg-rose-500 shadow-[0_0_6px_oklch(0.65_0.22_22/0.7)]",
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
  const [format, setFormat] = useState<"svg" | "png" | "fallback">(
    icon ? "svg" : "fallback",
  );

  if (!icon || format === "fallback") {
    return (
      <span
        aria-label="Generic bookmark icon"
        className="flex size-8 items-center justify-center text-muted-foreground"
      >
        <GlobeIcon className="size-7" />
      </span>
    );
  }

  return (
    <img
      src={bookmarkIconUrl(icon, format)}
      alt={`${title} icon`}
      width={32}
      height={32}
      className="size-8 object-contain"
      onError={() => setFormat(format === "svg" ? "png" : "fallback")}
    />
  );
}
