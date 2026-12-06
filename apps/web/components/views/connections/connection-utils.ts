import { formatDistanceToNow, isValid, parseISO } from "date-fns";
import { getScheduleFrequency } from "@/lib/helper";
import type { Connection } from "@/types/connection";
import { ApiError } from "@/lib/api-client";

export function connectionDetailState(
  detail: { data?: Connection; isLoading: boolean; error: Error | null },
  connections?: Connection[],
) {
  if (detail.error instanceof ApiError && detail.error.status === 404) return { kind: "not-found" } as const;
  if (!detail.data) return { kind: detail.isLoading ? "loading" : "retry" } as const;

  const summary = Array.isArray(connections) ? connections.find(item => item?.id === detail.data?.id) : undefined;
  const schedule = summary && typeof summary.backup_enabled === "boolean" &&
    (summary.cron_schedule == null || typeof summary.cron_schedule === "string") &&
    (summary.retention_days == null || typeof summary.retention_days === "number") &&
    (summary.retention_count == null || typeof summary.retention_count === "number")
    ? {
        ...detail.data,
        backup_enabled: summary.backup_enabled,
        cron_schedule: summary.cron_schedule,
        retention_days: summary.retention_days,
        retention_count: summary.retention_count,
      }
    : undefined;
  return {
    kind: "ready",
    connection: detail.data,
    schedule,
    lastBackup: typeof summary?.last_backup_time === "string" ? summary.last_backup_time : undefined,
    refreshFailed: !!detail.error,
  } as const;
}

export function connectionTime(value?: string) {
  if (!value) return "Never";
  const date = parseISO(value);
  return isValid(date) ? formatDistanceToNow(date, { addSuffix: true }) : "Unavailable";
}

export function scheduleLabel(connection: Connection) {
  if (!connection.backup_enabled) return "Manual";
  const labels: Record<string, string> = { hourly: "Hourly", daily: "Daily", weekly: "Weekly", monthly: "Monthly", test: "Every minute", custom: "Custom schedule" };
  return labels[getScheduleFrequency(connection.cron_schedule)] ?? "Scheduled";
}
