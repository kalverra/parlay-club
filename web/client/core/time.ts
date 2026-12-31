// Shared local-zone time formatting. Time elements and share/nudge messages
// both speak the reader's zone with the same weekday, hour, and minute shape.

export const localTimeFormat = new Intl.DateTimeFormat(undefined, {
  weekday: "short",
  hour: "numeric",
  minute: "2-digit",
});

export function parseLocalDate(iso: string | null | undefined): Date | null {
  if (!iso) {
    return null;
  }
  const when = new Date(iso);
  return Number.isNaN(when.getTime()) ? null : when;
}

export function formatLocalDate(when: Date): string {
  return localTimeFormat.format(when);
}
