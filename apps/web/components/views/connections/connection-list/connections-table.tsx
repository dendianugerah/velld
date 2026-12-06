"use client";

import Link from "next/link";
import { useState } from "react";
import { ArrowDown, ArrowUp, Clock3 } from "lucide-react";
import { LayerCard } from "@cloudflare/kumo/components/layer-card";
import { DatabaseMark } from "@/components/ui/database-mark";
import { typeLabels } from "@/types/base";
import { connectionTime, scheduleLabel } from "../connection-utils";
import type { Connection } from "@/types/connection";

export function ConnectionsTable({
  connections,
}: {
  connections: Connection[];
}) {
  const [sort, setSort] = useState<"name" | "lastBackup">("name");
  const [ascending, setAscending] = useState(true);
  const sorted = [...connections].sort(
    (a, b) =>
      (ascending ? 1 : -1) *
      (sort === "name"
        ? a.name.localeCompare(b.name)
        : (Date.parse(a.last_backup_time || "") || 0) -
          (Date.parse(b.last_backup_time || "") || 0)),
  );
  function sortBy(field: typeof sort) {
    setSort(field);
    setAscending(sort === field ? !ascending : true);
  }
  const SortIcon = ascending ? ArrowUp : ArrowDown;

  return (
    <LayerCard className="data-surface shadow-none">
      <div className="table-heading hidden grid-cols-[minmax(0,1fr)_150px_150px] items-center gap-4 border-b px-5 py-3 md:grid">
        <button
          type="button"
          onClick={() => sortBy("name")}
          className="flex w-fit items-center gap-2 rounded-sm focus-visible:outline focus-visible:outline-2 focus-visible:outline-ring"
          aria-label={`Sort by name${sort === "name" ? (ascending ? ", descending" : ", ascending") : ""}`}
        >
          Connection
          {sort === "name" && (
            <SortIcon className="h-3 w-3" aria-hidden="true" />
          )}
        </button>
        <span>Schedule</span>
        <button
          type="button"
          onClick={() => sortBy("lastBackup")}
          className="flex w-fit items-center gap-2 rounded-sm focus-visible:outline focus-visible:outline-2 focus-visible:outline-ring"
          aria-label="Sort by last backup"
        >
          Last backup
          {sort === "lastBackup" && (
            <SortIcon className="h-3 w-3" aria-hidden="true" />
          )}
        </button>
      </div>
      {sorted.map((connection) => {
        const href = `/connections/${connection.id}`;
        return (
          <div
            key={connection.id}
            className="grid grid-cols-1 items-center gap-x-4 gap-y-3 border-b px-4 py-4 last:border-b-0 sm:px-5 md:grid-cols-[minmax(0,1fr)_150px_150px]"
          >
            <div className="min-w-0">
              <Link
                href={href}
                className="group flex w-fit max-w-full items-center gap-3 rounded-md focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-ring"
              >
                <DatabaseMark type={connection.type} />
                <div className="min-w-0">
                  <p className="break-words text-[13px] font-medium group-hover:underline group-hover:underline-offset-4">
                    {connection.name}
                  </p>
                  <p className="mt-1 break-all text-[11px] text-muted-foreground">
                    {typeLabels[connection.type] ?? connection.type}
                    {connection.type !== "d1" && ` · ${connection.host}`}
                  </p>
                </div>
              </Link>
            </div>
            <div className="col-start-1 row-start-2 flex flex-wrap items-center gap-x-6 gap-y-2 ps-[52px] text-[11px] md:contents">
              <Link
                href={`${href}?tab=schedule`}
                className="inline-flex w-fit items-center gap-1.5 rounded-sm text-muted-foreground hover:text-foreground focus-visible:outline focus-visible:outline-2 focus-visible:outline-ring"
              >
                <Clock3 className="h-3 w-3" aria-hidden="true" />
                {scheduleLabel(connection)}
              </Link>
              <span className="text-muted-foreground">
                <span className="md:hidden">Last backup </span>
                {connectionTime(connection.last_backup_time)}
              </span>
            </div>
          </div>
        );
      })}
    </LayerCard>
  );
}
