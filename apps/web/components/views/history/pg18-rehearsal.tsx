"use client";

import { Button } from "@/components/ui/button";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { getPG18Report } from "@/lib/api/backups";
import { recoveryError } from "./recovery-error";

const issueGroups = [
  ["extension", "Extensions"],
  ["feature", "SQL and feature compatibility"],
  ["role", "Roles and permissions"],
  ["restore", "Other restore diagnostics"],
];

export function PG18Rehearsal({ backupId }: { backupId: string }) {
  const queryClient = useQueryClient();
  const queryKey = ["pg18-rehearsal", backupId];
  const reportQuery = useQuery({
    queryKey,
    queryFn: ({ signal }) => getPG18Report(backupId, "GET", signal),
    refetchInterval: query => query.state.data?.status === "pending" ? 1500 : false,
  });
  const start = useMutation({
    mutationFn: () => getPG18Report(backupId, "POST"),
    onSuccess: async report => {
      await queryClient.cancelQueries({ queryKey });
      queryClient.setQueryData(queryKey, report);
    },
  });

  const report = reportQuery.data;
  const running = start.isPending || report?.status === "pending";
  const finished = !running && (report?.status === "passed" || report?.status === "failed");
  return (
    <section aria-labelledby="pg18-heading" className="space-y-4">
      <h2 id="pg18-heading" className="text-lg font-semibold tracking-tight">Check an upgrade</h2>
      <Button type="button" variant="primary" onClick={() => start.mutate()} disabled={running || reportQuery.isPending} loading={running}>
        {running ? "Checking…" : "Run check"}
      </Button>
      {start.isError && <p role="alert" className="break-words text-sm text-destructive">{recoveryError(start.error, "Couldn’t start the upgrade check.")}</p>}
      {reportQuery.isError && <p role="alert" className="break-words text-sm text-destructive">{recoveryError(reportQuery.error, "Couldn’t load the report.")} <button type="button" className="underline" onClick={() => reportQuery.refetch()}>Retry</button></p>}
      {finished && (
          <div role="status" className="space-y-1">
            <p className={report.status === "failed" ? "text-sm font-medium text-destructive" : "text-sm font-medium"}>
              {report.status === "passed" ? "Restore passed" : "Upgrade check failed"}
              <span className="ms-2 text-xs font-normal text-muted-foreground">
                {report.source_version ? `PostgreSQL ${report.source_version} → ` : ""}
                {report.target_version === "latest" ? "Latest PostgreSQL" : `PostgreSQL ${report.target_version}`}
                {report.duration_ms > 0 && ` · ${(report.duration_ms / 1000).toFixed(1)}s`}
              </span>
            </p>
            {report.status === "failed" && <p role="alert" className="whitespace-pre-wrap break-words text-sm text-destructive">{report.message}</p>}
          </div>
      )}
      {finished && issueGroups.map(([category, label]) => {
        const issues = report.issues.filter(issue => issue.category === category);
        return issues.length > 0 && (
          <div key={category} className="space-y-1">
            <h3 className="text-xs font-medium">{label}</h3>
            <ul className="max-h-48 space-y-1 overflow-y-auto text-xs text-muted-foreground">
              {issues.map((issue, index) => (
                <li key={index} className="break-words"><span className="capitalize font-medium">{issue.severity}:</span> {issue.message}</li>
              ))}
            </ul>
          </div>
        );
      })}
      {finished && !!report.omitted_issues && <p className="text-xs text-muted-foreground">{report.omitted_issues} additional diagnostics omitted.</p>}
    </section>
  );
}
