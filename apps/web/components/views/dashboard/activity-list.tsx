"use client";

import Link from "next/link";
import {
  ArrowDownToLine,
  ArrowRight,
  Clock3,
  Database,
  HardDrive,
  RotateCw,
} from "lucide-react";
import { formatDistanceToNow, isValid, parseISO } from "date-fns";
import { useBackup } from "@/hooks/use-backup";
import { useConnections } from "@/hooks/use-connections";
import { backupDatabaseName } from "@/lib/backup-display";
import { formatSize } from "@/lib/helper";
import { typeLabels } from "@/types/base";
import { Button } from "@/components/ui/button";
import { DatabaseMark } from "@/components/ui/database-mark";
import { Skeleton } from "@/components/ui/skeleton";
import { BackupStatus } from "@/components/ui/backup-status";
import { PageHeader } from "@/components/layout/page-header";
import { AddConnectionDialog } from "@/components/views/connections/add-connection-dialog";
import { scheduleLabel } from "@/components/views/connections/connection-utils";
import { BackupIllustration } from "@/components/ui/backup-illustration";

function relativeTime(value?: string) {
  if (!value) return "No backups yet";
  const date = parseISO(value);
  return isValid(date)
    ? formatDistanceToNow(date, { addSuffix: true })
    : "Time unavailable";
}

const sectionLink =
  "inline-flex items-center gap-1.5 rounded-sm text-xs text-muted-foreground transition-colors hover:text-foreground focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-ring";

export function ActivityList() {
  const {
    backups,
    pagination,
    isLoading: backupsLoading,
    error: backupsError,
    refetch: refetchBackups,
    createBackup,
    isCreating,
    creatingConnectionId,
    downloadBackupFile,
    isDownloading,
    downloadingBackupId,
  } = useBackup();
  const {
    connections,
    isLoading: connectionsLoading,
    error: connectionsError,
    refetch,
  } = useConnections();
  const recent = [...(backups ?? [])]
    .sort((a, b) => Date.parse(b.created_at) - Date.parse(a.created_at))
    .slice(0, 5);
  const scheduled =
    connections?.filter((connection) => connection.backup_enabled).length ?? 0;

  return (
    <>
      <PageHeader
        title="Overview"
        action={connections?.length ? <AddConnectionDialog /> : undefined}
      />
      {connectionsLoading ? (
        <Skeleton className="mb-9 h-[130px] w-full rounded-xl" />
      ) : (
        !!connections?.length &&
        !connectionsError && (
          <section
            aria-label="Backup overview"
            className="mb-10 flex items-center justify-between gap-6 rounded-xl border border-border bg-muted/35 px-5 py-6 sm:px-7"
          >
            <dl className="grid flex-1 grid-cols-3 gap-4 sm:gap-8">
              <div>
                <dt className="mb-2 flex items-center gap-2 text-xs text-muted-foreground">
                  <Database
                    className="hidden h-3.5 w-3.5 sm:block"
                    aria-hidden="true"
                  />
                  Connections
                </dt>
                <dd className="text-[30px] font-medium leading-none tracking-[-0.05em] tabular-nums sm:text-[36px]">
                  {connections.length}
                </dd>
              </div>
              <div>
                <dt className="mb-2 flex items-center gap-2 text-xs text-muted-foreground">
                  <Clock3
                    className="hidden h-3.5 w-3.5 sm:block"
                    aria-hidden="true"
                  />
                  Scheduled
                </dt>
                <dd className="text-[30px] font-medium leading-none tracking-[-0.05em] tabular-nums sm:text-[36px]">
                  {scheduled}
                  <span className="ms-1 text-lg font-normal tracking-normal text-muted-foreground">
                    / {connections.length}
                  </span>
                </dd>
              </div>
              <div>
                <dt className="mb-2 flex items-center gap-2 text-xs text-muted-foreground">
                  <HardDrive
                    className="hidden h-3.5 w-3.5 sm:block"
                    aria-hidden="true"
                  />
                  Backups
                </dt>
                <dd className="text-[30px] font-medium leading-none tracking-[-0.05em] tabular-nums sm:text-[36px]">
                  {backupsLoading ? (
                    <Skeleton className="h-9 w-12" />
                  ) : backupsError ? (
                    <span aria-label="Unavailable">—</span>
                  ) : (
                    (pagination?.total ?? 0).toLocaleString()
                  )}
                </dd>
              </div>
            </dl>
            <BackupIllustration className="-my-6 hidden w-[150px] shrink-0 xl:block" />
          </section>
        )
      )}
      <div className="space-y-9">
        <section aria-labelledby="databases-heading">
          {(!!connections?.length ||
            connectionsLoading ||
            connectionsError) && (
            <div className="mb-4 flex items-center justify-between gap-3">
              <h2
                id="databases-heading"
                className="flex items-center gap-2 text-[13px] font-medium"
              >
                Connections
                {!!connections?.length && (
                  <span className="rounded-md bg-muted px-1.5 py-0.5 text-[10px] tabular-nums text-muted-foreground">
                    {connections.length}
                  </span>
                )}
              </h2>
              <Link href="/connections" className={sectionLink}>
                View all
                <ArrowRight className="h-3 w-3" aria-hidden="true" />
              </Link>
            </div>
          )}
          {connectionsLoading ? (
            <div className="data-surface space-y-3 p-4">
              {[1, 2, 3].map((key) => (
                <Skeleton key={key} className="h-14 w-full" />
              ))}
            </div>
          ) : connectionsError ? (
            <div
              role="alert"
              className="data-surface flex flex-wrap items-center justify-between gap-4 p-5 text-sm"
            >
              <p>Couldn’t load connections.</p>
              <Button variant="secondary" onClick={() => refetch()}>
                Try again
              </Button>
            </div>
          ) : connections?.length ? (
            <div className="data-surface">
              <div className="table-heading hidden grid-cols-[minmax(0,1fr)_120px_135px_100px] items-center gap-4 border-b px-5 py-2.5 md:grid">
                <span>Database</span>
                <span>Schedule</span>
                <span>Last backup</span>
                <span className="sr-only">Actions</span>
              </div>
              {connections.slice(0, 5).map((connection) => (
                <div
                  key={connection.id}
                  className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-4 gap-y-3 border-b px-4 py-4 last:border-b-0 sm:px-5 md:grid-cols-[minmax(0,1fr)_120px_135px_100px]"
                >
                  <Link
                    href={`/connections/${connection.id}`}
                    className="group col-span-2 flex min-w-0 items-center gap-3 rounded-md focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-ring md:col-span-1"
                  >
                    <DatabaseMark type={connection.type} />
                    <div className="min-w-0">
                      <p className="break-words text-[13px] font-medium group-hover:underline group-hover:underline-offset-4">
                        {connection.name}
                      </p>
                      <p className="mt-1 break-all text-[11px] text-muted-foreground">
                        {typeLabels[connection.type] ?? connection.type}
                        {connection.type !== "d1" &&
                          ` · ${connection.database || connection.database_name || connection.host}`}
                      </p>
                    </div>
                  </Link>
                  <Link
                    href={`/connections/${connection.id}?tab=schedule`}
                    aria-label={`View schedule for ${connection.name}`}
                    className="ms-[52px] inline-flex w-fit items-center gap-1.5 rounded-sm text-[11px] text-muted-foreground hover:text-foreground focus-visible:outline focus-visible:outline-2 focus-visible:outline-ring md:ms-0"
                  >
                    <Clock3 className="h-3 w-3" aria-hidden="true" />
                    {scheduleLabel(connection)}
                  </Link>
                  <p className="col-start-1 ms-[52px] -mt-1 text-[11px] text-muted-foreground md:col-auto md:ms-0 md:mt-0">
                    {relativeTime(connection.last_backup_time)}
                  </p>
                  <Button
                    variant="outline"
                    size="sm"
                    className="col-start-2 row-start-2 h-8 justify-self-end bg-card px-2.5 text-[11px] md:col-auto md:row-auto"
                    disabled={isCreating}
                    loading={
                      isCreating && creatingConnectionId === connection.id
                    }
                    onClick={() => createBackup(connection.id)}
                    aria-label={`Back up ${connection.name} now`}
                  >
                    {!(
                      isCreating && creatingConnectionId === connection.id
                    ) && <RotateCw aria-hidden="true" />}
                    {isCreating && creatingConnectionId === connection.id
                      ? "Starting…"
                      : "Back up"}
                  </Button>
                </div>
              ))}
            </div>
          ) : (
            <div className="flex min-h-[440px] flex-col items-center justify-center rounded-xl border border-border bg-muted/25 px-5 py-12 text-center sm:min-h-[500px]">
              <BackupIllustration className="mb-4 w-[240px] max-w-full" />
              <h2
                id="databases-heading"
                className="text-[24px] font-semibold tracking-[-0.04em]"
              >
                A home for your backups.
              </h2>
              <p className="mb-6 mt-2 max-w-[280px] text-[13px] leading-relaxed text-muted-foreground">
                Connect your first database to get started.
              </p>
              <AddConnectionDialog />
              <a
                href="https://velld.vercel.app/docs/databases"
                target="_blank"
                rel="noreferrer"
                className="mt-5 text-xs text-muted-foreground underline decoration-border underline-offset-4 hover:text-foreground"
              >
                Supported databases
                <span className="sr-only"> (opens in a new tab)</span>
              </a>
            </div>
          )}
        </section>
        {(!!connections?.length ||
          !!recent.length ||
          backupsLoading ||
          backupsError) && (
          <section aria-labelledby="recent-heading">
            <div className="mb-4 flex items-center justify-between gap-4">
              <h2 id="recent-heading" className="text-[13px] font-medium">
                Recent backups
              </h2>
              <Link href="/history" className={sectionLink}>
                View history
                <ArrowRight className="h-3 w-3" aria-hidden="true" />
              </Link>
            </div>
            <div className="data-surface">
              <div className="table-heading hidden grid-cols-[minmax(0,1fr)_100px_72px_120px_32px] items-center gap-4 border-b px-5 py-2.5 md:grid">
                <span>Backup</span>
                <span>Status</span>
                <span className="text-end">Size</span>
                <span>Created</span>
                <span className="sr-only">Download</span>
              </div>
              {backupsLoading ? (
                <div className="space-y-4 p-5">
                  <Skeleton className="h-10 w-full" />
                  <Skeleton className="h-10 w-full" />
                </div>
              ) : backupsError ? (
                <div
                  role="alert"
                  className="flex flex-wrap items-center justify-between gap-3 p-5 text-sm"
                >
                  <p>Couldn’t load backups.</p>
                  <Button variant="secondary" onClick={() => refetchBackups()}>
                    Try again
                  </Button>
                </div>
              ) : recent.length ? (
                recent.map((backup) => {
                  const connection = connections?.find(
                    (c) => c.id === backup.connection_id,
                  );
                  const filename =
                    backup.path.split(/[\\/]/).pop() || "Backup file";
                  return (
                    <div
                      key={backup.id}
                      className="grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-4 gap-y-2 border-b px-4 py-3.5 last:border-b-0 sm:px-5 md:grid-cols-[minmax(0,1fr)_100px_72px_120px_32px] md:gap-4"
                    >
                      <Link
                        href={`/history/${backup.id}`}
                        className="group min-w-0 rounded-sm focus-visible:outline focus-visible:outline-2 focus-visible:outline-ring"
                      >
                        <p className="break-words text-xs font-medium group-hover:underline group-hover:underline-offset-4">
                          {backupDatabaseName(backup) ||
                            connection?.name ||
                            "Database backup"}
                        </p>
                        <p
                          className="mt-1 truncate font-mono text-[10px] text-muted-foreground"
                          title={filename}
                        >
                          {filename}
                        </p>
                      </Link>
                      <BackupStatus status={backup.status} />
                      <span className="text-[11px] tabular-nums text-muted-foreground md:text-end">
                        {formatSize(backup.size)}
                        <span className="ms-2 md:hidden">
                          · {relativeTime(backup.created_at)}
                        </span>
                      </span>
                      <span className="hidden text-[11px] text-muted-foreground md:block">
                        {relativeTime(backup.created_at)}
                      </span>
                      <div className="justify-self-end">
                        {backup.status === "completed" && (
                          <Button
                            variant="ghost"
                            size="icon"
                            className="h-8 w-8 text-muted-foreground"
                            aria-label={`Download ${filename}`}
                            disabled={isDownloading}
                            loading={
                              isDownloading && downloadingBackupId === backup.id
                            }
                            onClick={() => downloadBackupFile(backup)}
                          >
                            <ArrowDownToLine
                              className="!h-3.5 !w-3.5"
                              aria-hidden="true"
                            />
                          </Button>
                        )}
                      </div>
                    </div>
                  );
                })
              ) : (
                <div className="flex flex-col items-center gap-2 px-5 py-10">
                  <HardDrive
                    className="mb-1 h-5 w-5 text-muted-foreground"
                    strokeWidth={1.4}
                    aria-hidden="true"
                  />
                  <p className="text-[13px] font-medium">No backups yet</p>
                  <p className="text-xs text-muted-foreground">
                    Start a backup from one of your connections.
                  </p>
                </div>
              )}
            </div>
          </section>
        )}
      </div>
    </>
  );
}
