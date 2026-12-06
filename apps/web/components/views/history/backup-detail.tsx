"use client";

import { useRef, useState } from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useQuery } from "@tanstack/react-query";
import { ArrowLeft, ChevronDown, ChevronRight, Download } from "lucide-react";
import { LayerCard } from "@cloudflare/kumo/components/layer-card";
import { Button as KumoButton } from "@cloudflare/kumo/components/button";
import { DropdownMenu } from "@cloudflare/kumo/components/dropdown";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Skeleton } from "@/components/ui/skeleton";
import {
  BackupStatus,
  RestoreCheckStatus,
} from "@/components/ui/backup-status";
import { getBackup } from "@/lib/api/backups";
import { ApiError } from "@/lib/api-client";
import { backupDatabaseName } from "@/lib/backup-display";
import { formatSize } from "@/lib/helper";
import { useBackup } from "@/hooks/use-backup";
import { RestorePanel } from "./restore-panel";
import { BranchPanel } from "./branch-panel";
import { SchemaDiffPanel } from "./schema-diff-panel";
import { PG18Rehearsal } from "./pg18-rehearsal";
import { typeLabels, type DatabaseType } from "@/types/base";
import { backupActions } from "./backup-actions";
import { recoveryError } from "./recovery-error";
import { DatabaseMark } from "@/components/ui/database-mark";

const dateLabel = (date?: string | null) =>
  date
    ? new Date(date).toLocaleString(undefined, {
        dateStyle: "medium",
        timeStyle: "short",
      })
    : "—";

export function BackupDetail({ id }: { id: string }) {
  const router = useRouter();
  const query = useSearchParams();
  const from = query.get("from") || "";
  const back = `/history${from ? `?${new URLSearchParams(from)}` : ""}`;
  const result = useQuery({
    queryKey: ["backup", id],
    queryFn: () => getBackup(id),
    refetchInterval: 10000,
    retry: (count, error) =>
      !(error instanceof ApiError && error.status === 404) && count < 2,
  });
  const { downloadBackupFile, isDownloading, deleteBackupById, isDeleting } =
    useBackup(undefined, false);
  const [deleting, setDeleting] = useState(false);
  const [deleteError, setDeleteError] = useState("");
  const deleteTrigger = useRef<HTMLButtonElement>(null);
  const backup = result.data;

  if (result.isPending)
    return (
      <div className="space-y-6">
        <Skeleton className="h-5 w-36" />
        <Skeleton className="h-24 w-full" />
        <Skeleton className="h-64 w-full" />
      </div>
    );
  if (!backup) {
    const notFound =
      result.error instanceof ApiError && result.error.status === 404;
    return (
      <div className="space-y-4">
        <Link href={back} className="text-xs text-muted-foreground">
          ← Backup history
        </Link>
        <h1 className="text-2xl font-semibold">
          {notFound ? "Backup not found" : "Couldn’t load this backup"}
        </h1>
        {!notFound && (
          <Button variant="outline" onClick={() => result.refetch()}>
            Try again
          </Button>
        )}
      </div>
    );
  }

  const complete = backup.status === "completed";
  const { canRestore, more } = backupActions(
    backup.database_type,
    backup.status,
  );
  const canUse = (action: string) => more.some((item) => item.id === action);
  const view = query.get("view");
  const check = backup.verification_status;
  const objectKey = backup.s3_object_key;
  const databaseName = backupDatabaseName(backup);
  const connectionName =
    backup.database_name &&
    backup.connection_name !== backup.database_name &&
    backup.connection_name !== databaseName
      ? backup.connection_name
      : "";
  const fileLocations = [
    ...(backup.database_type === "sqlite" && backup.database_name
      ? [["Database file", backup.database_name]]
      : []),
    ...(backup.path ? [["Local path", backup.path]] : []),
    ...(objectKey ? [["Object key", objectKey]] : []),
  ];
  const checkOutput = (
    <>
      {backup.verified_at && (
        <p className="text-xs text-muted-foreground">
          Checked {dateLabel(backup.verified_at)}
        </p>
      )}
      {backup.verification_message && (
        <pre className="max-h-80 overflow-auto whitespace-pre-wrap break-words rounded-md border bg-muted/30 p-3 font-mono text-xs">
          {backup.verification_message}
        </pre>
      )}
    </>
  );

  function changeView(nextView: string) {
    const next = new URLSearchParams(query.toString());
    if (nextView === view) next.delete("view");
    else next.set("view", nextView);
    window.history.pushState(
      null,
      "",
      `/history/${id}${next.size ? `?${next}` : ""}`,
    );
  }

  return (
    <div className="mx-auto max-w-[960px]">
      <Link
        href={back}
        className="mb-5 inline-flex items-center gap-1.5 rounded text-xs text-muted-foreground hover:text-foreground"
      >
        <ArrowLeft aria-hidden="true" className="h-3.5 w-3.5" />
        Backup history
      </Link>
      <div className="mb-7 flex flex-col justify-between gap-5 border-b pb-7 sm:flex-row sm:items-center">
        <div className="flex min-w-0 items-center gap-3">
          <DatabaseMark type={backup.database_type} />
          <div className="min-w-0">
            <h1 className="break-words text-[22px] font-semibold tracking-[-0.035em]">
              {databaseName || backup.connection_name || "Backup"}
            </h1>
            <p className="mt-1.5 break-words text-xs text-muted-foreground">
              {[
                connectionName,
                typeLabels[backup.database_type as DatabaseType] ??
                  backup.database_type,
                dateLabel(backup.created_at),
              ]
                .filter(Boolean)
                .join(" · ")}
            </p>
          </div>
        </div>
        {complete && (
          <div className="flex shrink-0 flex-wrap items-center gap-2">
            {canRestore && (
              <KumoButton
                variant="primary"
                className="tactile-button"
                aria-expanded={view === "restore"}
                aria-controls="restore-backup"
                onClick={() => changeView("restore")}
              >
                Restore
              </KumoButton>
            )}
            <KumoButton
              variant="secondary"
              disabled={isDownloading}
              onClick={() => downloadBackupFile(backup)}
            >
              <Download aria-hidden="true" className="h-4 w-4" />
              {isDownloading ? "Downloading…" : "Download"}
            </KumoButton>
            {more.length > 0 && (
              <DropdownMenu>
                <DropdownMenu.Trigger
                  render={
                    <KumoButton variant="secondary">
                      Advanced
                      <ChevronDown aria-hidden="true" className="size-4" />
                    </KumoButton>
                  }
                />
                <DropdownMenu.Content align="end">
                  {more.map((action) => (
                    <DropdownMenu.Item
                      key={action.id}
                      onClick={() => changeView(action.id)}
                    >
                      {action.label}
                    </DropdownMenu.Item>
                  ))}
                </DropdownMenu.Content>
              </DropdownMenu>
            )}
          </div>
        )}
      </div>
      {result.isError && (
        <p role="alert" className="mb-4 text-xs text-destructive">
          Couldn’t refresh.{" "}
          <button className="underline" onClick={() => result.refetch()}>
            Try again
          </button>
        </p>
      )}
      <section aria-label="Backup overview">
        <LayerCard className="data-surface shadow-none">
          <dl className="grid grid-cols-2 gap-5 bg-muted/35 p-5 sm:grid-cols-4 sm:p-6">
            <div>
              <dt className="mb-1.5 text-xs text-muted-foreground">
                Backup status
              </dt>
              <dd>
                <BackupStatus status={backup.status} />
              </dd>
            </div>
            <div>
              <dt className="mb-1.5 text-xs text-muted-foreground">
                File size
              </dt>
              <dd className="text-sm font-medium tabular-nums">
                {formatSize(backup.size)}
              </dd>
            </div>
            <div>
              <dt className="mb-1.5 text-xs text-muted-foreground">Storage</dt>
              <dd className="text-sm font-medium">
                {objectKey ? "Object storage" : "Local"}
              </dd>
            </div>
            <div>
              <dt className="mb-1.5 text-xs text-muted-foreground">
                Restore check
              </dt>
              <dd>
                <RestoreCheckStatus status={check || "skipped"} />
              </dd>
            </div>
          </dl>
          {(backup.verification_message || backup.verified_at) &&
            (check === "failed" ? (
              <div role="alert" className="space-y-2 border-t px-4 py-3">
                {checkOutput}
              </div>
            ) : (
              <details className="group border-t">
                <summary className="flex cursor-pointer list-none items-center gap-1.5 px-4 py-3 text-sm font-medium hover:bg-muted/50 focus-visible:outline focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-primary">
                  <ChevronRight
                    aria-hidden="true"
                    className="size-4 shrink-0 text-muted-foreground group-open:rotate-90"
                  />
                  Restore check output
                </summary>
                <div className="space-y-2 px-4 pb-4">{checkOutput}</div>
              </details>
            ))}
          {fileLocations.length > 0 && (
            <dl
              aria-label="Backup files"
              className="divide-y border-t px-4 text-sm"
            >
              {fileLocations.map(([label, value]) => (
                <div
                  key={label}
                  className="grid gap-1.5 py-3 sm:grid-cols-[120px_minmax(0,1fr)] sm:gap-4"
                >
                  <dt className="text-muted-foreground">{label}</dt>
                  <dd className="min-w-0 break-all font-mono text-xs">
                    {value}
                  </dd>
                </div>
              ))}
            </dl>
          )}
        </LayerCard>
      </section>
      {canRestore && (
        <section
          id="restore-backup"
          hidden={view !== "restore"}
          aria-label="Restore backup"
          className="form-surface mt-6 p-5 sm:p-6"
        >
          <RestorePanel backup={backup} />
        </section>
      )}
      {canUse("branch") && (
        <section
          hidden={view !== "branch"}
          aria-label="Open a test database"
          className="form-surface mt-6 p-5 sm:p-6"
        >
          <BranchPanel backup={backup} />
        </section>
      )}
      {canUse("compare") && (
        <section
          hidden={view !== "compare"}
          aria-label="Compare with another backup"
          className="form-surface mt-6 p-5 sm:p-6"
        >
          <SchemaDiffPanel backup={backup} />
        </section>
      )}
      {canUse("pg18") && view === "pg18" && (
        <div className="form-surface mt-6 p-5 sm:p-6">
          <PG18Rehearsal backupId={id} />
        </div>
      )}
      <div className="mt-5 flex justify-end">
        <Button
          ref={deleteTrigger}
          variant="ghost"
          size="sm"
          className="text-destructive"
          onClick={() => {
            setDeleteError("");
            setDeleting(true);
          }}
        >
          Delete backup
        </Button>
      </div>
      <Dialog
        open={deleting}
        onOpenChange={(open) => {
          if (!isDeleting) setDeleting(open);
        }}
      >
        <DialogContent
          onCloseAutoFocus={(event) => {
            event.preventDefault();
            deleteTrigger.current?.focus();
          }}
        >
          <DialogHeader>
            <DialogTitle>Delete this backup?</DialogTitle>
            <DialogDescription>
              {objectKey
                ? "This also deletes the object storage copy."
                : "This can’t be undone."}
            </DialogDescription>
          </DialogHeader>
          {deleteError && (
            <p role="alert" className="text-sm text-destructive">
              {deleteError}
            </p>
          )}
          <DialogFooter>
            <Button
              variant="outline"
              disabled={isDeleting}
              onClick={() => setDeleting(false)}
            >
              Cancel
            </Button>
            <Button
              variant="destructive"
              disabled={isDeleting}
              onClick={() =>
                deleteBackupById(id, {
                  onSuccess: () => router.push(back),
                  onError: (error) =>
                    setDeleteError(
                      recoveryError(
                        error,
                        "Couldn’t delete this backup. Try again.",
                      ),
                    ),
                })
              }
            >
              {isDeleting ? "Deleting…" : "Delete backup"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  );
}
