"use client";

import { useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Button } from "@/components/ui/button";
import { Select } from "@/components/ui/select";
import { compareBackupSchema, getBackups } from "@/lib/api/backups";
import type { BackupList } from "@/types/backup";
import { copyRecoveryOutput, RecoveryAlert, useRecoveryRequest } from "../recovery-helpers";
import { recoveryError } from "./recovery-error";

export function SchemaDiffPanel({ backup }: { backup: BackupList }) {
  const [mode, setMode] = useState("backup");
  const [page, setPage] = useState(1);
  const [target, setTarget] = useState("");
  const [sql, setSQL] = useState<string | null>(null);
  const { error, setError, pending, run } = useRecoveryRequest();
  const [copyStatus, setCopyStatus] = useState("");
  const output = useRef<HTMLTextAreaElement>(null);
  const filters = { page, limit: 25, status: "completed", engine: backup.database_type };
  const { data, isPending, error: backupsError, refetch } = useQuery({
    queryKey: ["backups", filters],
    queryFn: () => getBackups(filters),
    enabled: mode === "backup",
  });
  const candidates = (data?.data ?? []).filter(item => item.id !== backup.id &&
    item.status === "completed" && item.database_type === backup.database_type);
  const pages = data?.pagination?.total_pages ?? 1;
  const candidateItems = Object.fromEntries(candidates.map(item => [item.id, `${item.database_name || item.connection_name} · ${new Date(item.created_at).toLocaleString()}`]));

  function clearResult() {
    setSQL(null);
    setError("");
    setCopyStatus("");
  }

  function compare() {
    clearResult();
    return run("Couldn’t compare the schemas.",
      signal => compareBackupSchema(backup.id, mode === "live" ? { target_live: true } : { target_backup_id: target }, signal),
      setSQL);
  }

  async function copy() {
    if (!sql) return;
    setCopyStatus(await copyRecoveryOutput(sql, output, "Copied."));
  }

  function selectPage(nextPage: number) {
    setPage(nextPage);
    setTarget("");
    clearResult();
  }

  function download() {
    if (!sql) return;
    const url = URL.createObjectURL(new Blob([sql], {type: "application/sql"}));
    const link = document.createElement("a");
    link.href = url;
    link.download = `schema-diff-${backup.id}.sql`;
    link.click();
    URL.revokeObjectURL(url);
  }
  return <div className="space-y-5">
      <h2 className="text-lg font-semibold tracking-tight">Compare with another backup</h2>
      <div className="max-w-lg space-y-2 text-sm">
        <span className="block">Target</span>
        <Select aria-label="Target" value={mode} disabled={pending} onValueChange={value => { setMode(value ?? "backup"); clearResult(); }} items={{ live: "Live database", backup: "Another backup" }} className="w-full">
          <Select.Option value="live">Live database</Select.Option>
          <Select.Option value="backup">Another backup</Select.Option>
        </Select>
      </div>
      {mode === "backup" && <div className="min-w-0 max-w-lg space-y-2 text-sm">
        <span className="block">Target backup</span>
        <Select aria-label="Target backup" value={target} disabled={pending || isPending || !candidates.length} onValueChange={value => { setTarget(value ?? ""); clearResult(); }} items={candidateItems} placeholder={candidates.length ? "Choose a backup" : "No matching backups"} className="w-full">
          {candidates.map(({ id }) => <Select.Option key={id} value={id}>{candidateItems[id]}</Select.Option>)}
        </Select>
        {backupsError && <div role="alert" className="space-y-2 text-sm text-destructive"><p>{recoveryError(backupsError, "Couldn’t load backups.")}</p><Button variant="outline" size="sm" onClick={() => refetch()}>Try again</Button></div>}
        {(pages > 1 || page > 1) && <div className="flex items-center gap-2 text-xs">
          <Button variant="outline" size="sm" disabled={pending || page <= 1} onClick={() => selectPage(page - 1)}>Previous</Button>
          <span>Page {page}</span>
          <Button variant="outline" size="sm" disabled={pending || page >= pages} onClick={() => selectPage(page + 1)}>Next</Button>
        </div>}
      </div>}
      {error && <RecoveryAlert preserveWhitespace>{error}</RecoveryAlert>}
      {sql === "" && <p role="status" className="text-sm">No differences in compared objects.</p>}
      {sql && <label className="block min-w-0 space-y-2 text-sm">
        <span>Migration SQL</span>
        <textarea ref={output} readOnly value={sql} rows={16} spellCheck={false} className="w-full min-w-0 rounded-lg border border-input bg-muted p-4 font-mono text-[16px] leading-relaxed focus-visible:outline focus-visible:outline-2 focus-visible:outline-ring md:text-[14px]" />
      </label>}
      {copyStatus && <p role="status" className="text-xs text-muted-foreground">{copyStatus}</p>}
      <div className="flex flex-wrap gap-2">
        {sql && <Button variant="outline" onClick={copy}>Copy SQL</Button>}
        {sql && <Button variant="outline" onClick={download}>Download SQL</Button>}
        <Button onClick={compare} loading={pending} disabled={pending || (mode === "backup" && !candidates.some(item => item.id === target))}>
          {pending ? "Comparing…" : "Compare"}
        </Button>
      </div>
    </div>;
}
