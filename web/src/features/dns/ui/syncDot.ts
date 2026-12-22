/** Glowing dot colour for an FQDN sync indicator. */
export function syncDotClass(synced: boolean): string {
  return synced
    ? "bg-emerald-500 shadow-[0_0_6px_oklch(0.7_0.18_152/0.6)]"
    : "bg-rose-500 shadow-[0_0_6px_oklch(0.65_0.22_22/0.7)]";
}
