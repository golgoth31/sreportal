import { AlertTriangleIcon, ChevronDownIcon, SearchXIcon } from "lucide-react";
import { useState } from "react";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Collapsible,
  CollapsibleContent,
  CollapsibleTrigger,
} from "@/components/ui/collapsible";
import { Skeleton } from "@/components/ui/skeleton";
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { cn } from "@/lib/utils";
import {
  failingStepCount,
  formatPeriodWindow,
  formatResourceRef,
  formatScalerContext,
  formatScalerNextChange,
  scalerStateLabel,
  stepHasFailures,
  type Scaler,
  type ScalerResource,
  type ScalerStep,
} from "../domain/scaler.types";

interface ScalerListProps {
  scalers: readonly Scaler[];
  isLoading: boolean;
  hasFilters: boolean;
  onClearFilters: () => void;
  /** Sync error from the list response; changes the empty-state copy. */
  syncError?: string;
}

export function ScalerList({
  scalers,
  isLoading,
  hasFilters,
  onClearFilters,
  syncError = "",
}: ScalerListProps) {
  if (isLoading) {
    return (
      <div
        className="flex flex-col gap-[var(--density-gap)]"
        aria-label="Loading scalers"
      >
        {Array.from({ length: 3 }).map((_, i) => (
          <Skeleton key={i} className="h-[var(--row-height)] w-full rounded-md" />
        ))}
      </div>
    );
  }

  if (scalers.length === 0) {
    return (
      <div className="flex flex-col items-center justify-center py-16 gap-4 text-center">
        <SearchXIcon className="size-10 text-muted-foreground" />
        <p className="text-muted-foreground text-sm">
          {syncError
            ? `Scaler data unavailable: ${syncError}`
            : "No scalers are routed to this portal."}
        </p>
        {hasFilters && (
          <Button variant="outline" size="sm" onClick={onClearFilters}>
            Clear filters
          </Button>
        )}
      </div>
    );
  }

  return (
    <div className="flex flex-col gap-3">
      {scalers.map((scaler) => (
        <ScalerCard key={`${scaler.kind}/${scaler.name}`} scaler={scaler} />
      ))}
    </div>
  );
}

function ScalerCard({ scaler }: { scaler: Scaler }) {
  const [open, setOpen] = useState(false);
  const [selectedStep, setSelectedStep] = useState<string | null>(null);
  const state = scalerStateLabel(scaler.periodType);
  const next = formatScalerNextChange(scaler);
  const context = formatScalerContext(scaler);
  // Server counts are authoritative (a Flow sums its steps).
  const { successCount, failedCount } = scaler;
  const failingSteps = failingStepCount(scaler);
  const isFlow = scaler.kind === "Flow" || scaler.steps.length > 0;
  const selected = scaler.steps.find((step) => step.name === selectedStep);
  const counts = isFlow
    ? failingSteps > 0
      ? `${failingSteps} step${failingSteps === 1 ? "" : "s"} failing`
      : `${scaler.steps.length} step${scaler.steps.length === 1 ? "" : "s"}`
    : `${successCount} ok · ${failedCount} failed`;

  return (
    <Collapsible open={open} onOpenChange={setOpen}>
      <article className="surface overflow-hidden">
        <CollapsibleTrigger asChild>
          <button
            type="button"
            className="w-full grid grid-cols-[1fr_auto] gap-3 px-4 py-3 text-left"
            aria-expanded={open}
          >
            <div className="min-w-0 space-y-1.5">
              <div className="flex items-center gap-2 flex-wrap">
                <span className="font-mono text-sm font-semibold tracking-tight">
                  {scaler.name}
                </span>
                <Badge
                  variant="outline"
                  className={cn(
                    state === "DOWN" &&
                      "border-amber-500/40 bg-amber-500/10 text-amber-700 dark:text-amber-400",
                    state === "UP" &&
                      "border-emerald-500/40 bg-emerald-500/10 text-emerald-700 dark:text-emerald-400",
                    state === "IDLE" && "text-muted-foreground",
                  )}
                >
                  {state}
                </Badge>
                {scaler.dryRun && <Badge variant="secondary">Dry run</Badge>}
                {scaler.stale && <Badge variant="secondary">Stale</Badge>}
                <ReadyBadge
                  ready={scaler.ready}
                  reason={scaler.readyReason}
                  message={scaler.readyMessage}
                />
                <span className="text-muted-foreground text-xs font-mono">
                  {counts}
                </span>
              </div>
              {context ? (
                <p className="text-muted-foreground text-xs font-mono">{context}</p>
              ) : null}
              {scaler.scheduleError && (
                <p
                  role="alert"
                  className="flex items-start gap-1.5 text-xs text-amber-600 dark:text-amber-400"
                >
                  <AlertTriangleIcon className="size-3.5 shrink-0 mt-px" />
                  <span className="break-words">
                    Schedule unparseable: {scaler.scheduleError}
                  </span>
                </p>
              )}
              {scaler.failed.length > 0 && (
                <ul className="space-y-0.5">
                  {scaler.failed.map((row) => (
                    <li
                      key={`${row.kind}/${row.namespace}/${row.name}`}
                      className="text-xs font-mono text-destructive"
                    >
                      {formatResourceRef(row)}
                    </li>
                  ))}
                </ul>
              )}
            </div>
            <div className="flex items-start gap-2 shrink-0">
              {next ? (
                <span className="text-xs font-mono whitespace-nowrap pt-0.5">
                  {next}
                </span>
              ) : null}
              <ChevronDownIcon
                className={cn(
                  "size-4 text-muted-foreground shrink-0 mt-1 transition-transform duration-200",
                  open && "rotate-180",
                )}
                aria-hidden="true"
              />
            </div>
          </button>
        </CollapsibleTrigger>
        <CollapsibleContent>
          <div className="border-t border-border px-4 py-3 space-y-3">
            <PeriodList scaler={scaler} />
            <ResourceSelector scaler={scaler} />
            {!isFlow && (
              <>
                <ResourceRows title="Success" rows={scaler.success} />
                <ResourceRows title="Failed" rows={scaler.failed} tone="failed" />
              </>
            )}
            {isFlow && (
              <FlowSteps
                steps={scaler.steps}
                selectedName={selectedStep}
                onSelect={setSelectedStep}
                selected={selected}
              />
            )}
          </div>
        </CollapsibleContent>
      </article>
    </Collapsible>
  );
}

/**
 * Ready condition badge. "False" is destructive (reason inline, message in a
 * tooltip), "Unknown" is muted, "True" and empty render nothing.
 */
function ReadyBadge({
  ready,
  reason,
  message,
}: {
  ready: string;
  reason: string;
  message: string;
}) {
  if (ready === "False") {
    const badge = (
      <Badge variant="destructive">
        {reason ? `Not ready: ${reason}` : "Not ready"}
      </Badge>
    );
    if (!message) return badge;
    return (
      <TooltipProvider>
        <Tooltip>
          <TooltipTrigger asChild>{badge}</TooltipTrigger>
          <TooltipContent>{message}</TooltipContent>
        </Tooltip>
      </TooltipProvider>
    );
  }
  if (ready === "Unknown") {
    const badge = (
      <Badge variant="secondary">
        {reason ? `Ready unknown: ${reason}` : "Ready unknown"}
      </Badge>
    );
    if (!message) return badge;
    return (
      <TooltipProvider>
        <Tooltip>
          <TooltipTrigger asChild>{badge}</TooltipTrigger>
          <TooltipContent>{message}</TooltipContent>
        </Tooltip>
      </TooltipProvider>
    );
  }
  return null;
}

function PeriodList({ scaler }: { scaler: Scaler }) {
  if (scaler.periods.length === 0) return null;
  return (
    <section className="space-y-1">
      <h3 className="text-xs font-medium uppercase tracking-wider text-muted-foreground">
        Windows
      </h3>
      <ul className="space-y-1">
        {scaler.periods.map((period) => (
          <li key={`${period.name}/${period.type}/${period.start}`} className="text-xs font-mono">
            {formatPeriodWindow(period)}
          </li>
        ))}
      </ul>
    </section>
  );
}

function ResourceSelector({ scaler }: { scaler: Scaler }) {
  const bits = [
    scaler.kind,
    scaler.resourceTypes.join(", "),
    scaler.namespaces.length > 0 ? scaler.namespaces.join(", ") : "",
    scaler.excludeNamespaces.length > 0
      ? `exclude ${scaler.excludeNamespaces.join(", ")}`
      : "",
    scaler.projectId,
    scaler.region,
  ].filter(Boolean);

  return (
    <section className="space-y-1">
      <h3 className="text-xs font-medium uppercase tracking-wider text-muted-foreground">
        Resource selector
      </h3>
      <p className="text-xs font-mono">{bits.join(" · ") || "—"}</p>
    </section>
  );
}

function ResourceRows({
  title,
  rows,
  tone,
}: {
  title: string;
  rows: readonly ScalerResource[];
  tone?: "failed";
}) {
  if (rows.length === 0) return null;
  return (
    <section className="space-y-1">
      <h3 className="text-xs font-medium uppercase tracking-wider text-muted-foreground">
        {title}
      </h3>
      <ul className="space-y-1">
        {rows.map((row) => (
          <li
            key={`${title}/${row.kind}/${row.namespace}/${row.name}`}
            className={cn(
              "text-xs font-mono",
              tone === "failed" && "text-destructive",
            )}
          >
            {row.kind}
            {row.namespace ? ` · ${row.namespace}` : ""}
            {` · ${row.name}`}
            {row.detail ? ` · ${row.detail}` : ""}
          </li>
        ))}
      </ul>
    </section>
  );
}

function FlowSteps({
  steps,
  selectedName,
  onSelect,
  selected,
}: {
  steps: readonly ScalerStep[];
  selectedName: string | null;
  onSelect: (name: string | null) => void;
  selected: ScalerStep | undefined;
}) {
  return (
    <section className="space-y-2">
      <h3 className="text-xs font-medium uppercase tracking-wider text-muted-foreground">
        Steps
      </h3>
      {steps.length === 0 ? (
        <p className="text-muted-foreground text-xs">No steps.</p>
      ) : (
        <ul className="space-y-1">
          {steps.map((step) => {
            const active = selectedName === step.name;
            return (
              <li key={step.name}>
                <button
                  type="button"
                  className={cn(
                    "w-full text-left text-xs font-mono rounded px-2 py-1.5 transition-colors",
                    "hover:bg-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                    active && "bg-primary/10 text-primary",
                    stepHasFailures(step) && "text-destructive",
                  )}
                  aria-pressed={active}
                  onClick={() => onSelect(active ? null : step.name)}
                >
                  {step.name}
                  {step.kind ? ` · ${step.kind}` : ""}
                  {` · ${step.successCount} ok · ${Math.max(step.failedCount, step.failed.length)} failed`}
                  {step.ready === "False" && " · not ready"}
                  {step.ready === "Unknown" && " · ready unknown"}
                </button>
              </li>
            );
          })}
        </ul>
      )}
      {selected && <StepDetail step={selected} />}
    </section>
  );
}

function StepDetail({ step }: { step: ScalerStep }) {
  if (step.failed.length > 0) {
    return <ResourceRows title="Failed" rows={step.failed} tone="failed" />;
  }
  return (
    <p className="text-xs font-mono text-muted-foreground">
      {step.successCount} ok · {step.failedCount} failed
    </p>
  );
}
