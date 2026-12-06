"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  createBackupBranch,
  deleteTestDatabase,
  listTestDatabases,
  type BackupBranch,
  type TestDatabase,
} from "@/lib/api/backups";
import type { BackupList } from "@/types/backup";
import { recoveryError } from "./recovery-error";

export function BranchPanel({ backup }: { backup: BackupList }) {
  const [branch, setBranch] = useState<BackupBranch | null>(null);
  const [active, setActive] = useState<TestDatabase[]>([]);
  const [loadingList, setLoadingList] = useState(true);
  const [error, setError] = useState("");
  const [pending, setPending] = useState(false);
  const [confirmDeleteId, setConfirmDeleteId] = useState<string | null>(null);
  const [deletingId, setDeletingId] = useState<string | null>(null);
  const [copyStatus, setCopyStatus] = useState("");
  const request = useRef<AbortController | null>(null);
  const connection = useRef<HTMLInputElement>(null);

  const loadActive = useCallback(async (signal?: AbortSignal) => {
    try {
      const items = await listTestDatabases(backup.id, signal);
      if (!signal?.aborted) setActive(items);
    } catch {
      // Keep current list on transient refresh failure.
    } finally {
      if (!signal?.aborted) setLoadingList(false);
    }
  }, [backup.id]);

  useEffect(() => {
    const controller = new AbortController();
    setLoadingList(true);
    setBranch(null);
    setConfirmDeleteId(null);
    setError("");
    void loadActive(controller.signal);
    return () => {
      controller.abort();
      request.current?.abort();
    };
  }, [backup.id, loadActive]);

  async function create() {
    const controller = new AbortController();
    request.current = controller;
    setError("");
    setCopyStatus("");
    setPending(true);
    try {
      const created = await createBackupBranch(backup.id, controller.signal);
      setBranch(created);
      await loadActive();
    } catch (err) {
      if (controller.signal.aborted) return;
      setError(recoveryError(err, "Couldn’t open a test database."));
    } finally {
      if (!controller.signal.aborted) setPending(false);
    }
  }

  async function handleDelete(id: string) {
    setError("");
    setDeletingId(id);
    try {
      await deleteTestDatabase(id);
      setConfirmDeleteId(null);
      if (branch?.id === id) setBranch(null);
      await loadActive();
    } catch (err) {
      setError(recoveryError(err, "Couldn’t delete the test database."));
      await loadActive();
    } finally {
      setDeletingId(null);
    }
  }

  async function copy() {
    if (!branch) return;
    try {
      await navigator.clipboard.writeText(branch.connection_string);
      setCopyStatus("Copied");
    } catch {
      connection.current?.select();
      setCopyStatus("Clipboard unavailable. Copy the selected text manually.");
    }
  }

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="text-lg font-semibold tracking-tight">Open a test database</h2>
        <Button onClick={create} disabled={pending}>
          {pending ? "Opening…" : "Open database"}
        </Button>
      </div>

      {error && (
        <p role="alert" className="whitespace-pre-wrap break-words text-sm text-destructive">
          {error}
        </p>
      )}

      {branch && (
        <div className="min-w-0 space-y-2 rounded-md border p-3">
          <div className="flex items-center justify-between gap-2">
            <label htmlFor="branch-connection" className="text-sm font-medium">
              Connection string (shown once)
            </label>
            <Button variant="secondary" size="sm" onClick={copy}>
              Copy connection string
            </Button>
          </div>
          <Input
            id="branch-connection"
            ref={connection}
            className="font-mono text-xs"
            readOnly
            value={branch.connection_string}
          />
          <p className="text-xs text-muted-foreground">
            Partially masked · Expires {new Date(branch.expires_at).toLocaleString()}
          </p>
          {copyStatus && (
            <p role="status" className="text-sm text-muted-foreground">
              {copyStatus}
            </p>
          )}
        </div>
      )}

      {!loadingList && active.length > 0 && (
        <div className="space-y-2">
          <h3 className="text-sm font-medium">Active test databases</h3>
          <ul className="divide-y rounded-md border">
            {active.map((item) => {
              const isConfirming = confirmDeleteId === item.id;
              const isDeleting = deletingId === item.id;
              const needsRetry = item.state === "deleting";
              return (
                <li key={item.id} className="space-y-2 p-3 text-sm">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="min-w-0">
                      <p className="truncate font-mono text-xs font-medium">
                        {item.container_name || item.database_name}
                      </p>
                      <p className="text-xs text-muted-foreground">
                        {needsRetry ? "Cleanup pending" : `Expires ${new Date(item.expires_at).toLocaleString()}`}
                      </p>
                      {item.last_error && (
                        <p className="mt-1 text-xs text-destructive">{item.last_error}</p>
                      )}
                    </div>
                    {!isConfirming && (
                      <Button
                        variant="destructive"
                        size="sm"
                        disabled={isDeleting}
                        onClick={() => setConfirmDeleteId(item.id)}
                      >
                        {needsRetry ? "Retry delete" : "Delete test database"}
                      </Button>
                    )}
                  </div>
                  {isConfirming && (
                    <div className="flex flex-wrap items-center justify-between gap-2 rounded bg-muted/50 p-2.5 text-xs">
                      <span className="text-muted-foreground">
                        Stops the container and deletes its test data. Your original database and backup are untouched.
                      </span>
                      <div className="flex gap-2">
                        <Button
                          variant="outline"
                          size="sm"
                          disabled={isDeleting}
                          onClick={() => setConfirmDeleteId(null)}
                        >
                          Cancel
                        </Button>
                        <Button
                          variant="destructive"
                          size="sm"
                          disabled={isDeleting}
                          onClick={() => handleDelete(item.id)}
                        >
                          {isDeleting ? "Deleting…" : "Confirm delete"}
                        </Button>
                      </div>
                    </div>
                  )}
                </li>
              );
            })}
          </ul>
        </div>
      )}

      <p className="text-xs text-muted-foreground">
        Copies keep running after you close this page until you delete them or they expire after 24 hours while Velld and Docker are running.
      </p>
    </div>
  );
}
