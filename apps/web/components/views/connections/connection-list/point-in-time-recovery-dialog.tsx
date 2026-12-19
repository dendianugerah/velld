"use client";

import { useState } from "react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { apiRequest } from "@/lib/api-client";
import type { BackupBranch } from "@/lib/api/backups";
import type { Connection } from "@/types/connection";
import {
  RecoveryAlert,
  RecoveryDialogLayout,
  useInitialRecoveryData,
  useRecoveryRequest,
} from "../../recovery-helpers";

type RecoveryStatus = { from?: string; through?: string };
const recoveryFailure = "Point-in-time recovery failed.";
const heading = {
  title: "Point-in-time recovery",
  helpLabel: "About point-in-time recovery",
  help: "Restores an unmasked copy to a temporary Docker database without overwriting the source.",
};

async function loadStatus(endpoint: string, signal: AbortSignal) {
  const { data } = await apiRequest<{ data: RecoveryStatus }>(endpoint, {
    signal,
  });
  return data;
}

export function PointInTimeRecoveryDialog({
  connection,
  onClose = () => {},
  inline = false,
}: {
  connection: Connection;
  onClose?: () => void;
  inline?: boolean;
}) {
  const endpoint = `/api/connections/${encodeURIComponent(connection.id)}/pitr`;
  const mysql = connection.type === "mysql";
  const [target, setTarget] = useState("");
  const [recovered, setRecovered] = useState<BackupBranch | null>(null);
  const [removing, setRemoving] = useState(false);
  const [operation, setOperation] = useState<"prepare" | "restore" | "remove">(
    "prepare",
  );
  const { pending, error, setError, run } = useRecoveryRequest(endpoint);
  const { data: status, setData: setStatus } = useInitialRecoveryData(
    endpoint,
    loadStatus,
    setError,
    recoveryFailure,
  );

  function remove() {
    setOperation("remove");
    return run(
      recoveryFailure,
      (signal) => apiRequest(endpoint, { method: "DELETE", signal }),
      () => {
        setStatus({});
        setRemoving(false);
        setTarget("");
      },
    );
  }

  function prepare() {
    setOperation("prepare");
    return run(
      recoveryFailure,
      (signal) =>
        apiRequest<{ data: RecoveryStatus }>(endpoint, {
          method: "POST",
          body: "{}",
          signal,
        }),
      ({ data }) => setStatus(data),
    );
  }

  function restore() {
    const date = new Date(target);
    if (!Number.isFinite(date.getTime())) {
      setError("Choose a valid timestamp.");
      return;
    }
    setOperation("restore");
    return run(
      recoveryFailure,
      (signal) =>
        apiRequest<{ data: BackupBranch }>(endpoint, {
          method: "POST",
          body: JSON.stringify({ target: date.toISOString() }),
          signal,
        }),
      ({ data }) => setRecovered(data),
    );
  }

  return (
    <RecoveryDialogLayout
      inline={inline}
      onClose={onClose}
      heading={heading}
      description={`Restore an unmasked copy of ${connection.name} in a temporary Docker database. The source is not overwritten.`}
      finished={!!recovered}
      onCloseAutoFocus={(event) => {
        const trigger = document.getElementById(
          `connection-actions-${connection.id}`,
        );
        if (trigger) {
          event.preventDefault();
          trigger.focus();
        }
      }}
      actions={
        !recovered &&
        status && (
          <Button
            disabled={pending || (!!status.from && !target)}
            loading={
              pending && operation === (status.from ? "restore" : "prepare")
            }
            onClick={status.from ? restore : prepare}
          >
            {status.from ? "Restore copy" : "Create baseline"}
          </Button>
        )
      }
    >
      {error && <RecoveryAlert>{error}</RecoveryAlert>}
      {recovered ? (
        <div className="space-y-2">
          <label htmlFor="pitr-connection" className="text-sm font-medium">
            Connection string
          </label>
          <Input
            id="pitr-connection"
            value={recovered.connection_string}
            readOnly
            className="font-mono"
            onFocus={(event) => event.currentTarget.select()}
          />
          <p className="text-sm text-muted-foreground">
            Unmasked copy · Expires{" "}
            {new Date(recovered.expires_at).toLocaleString()}
          </p>
        </div>
      ) : status?.from ? (
        <div className="space-y-2">
          <p className="text-sm text-muted-foreground">
            Baseline: {new Date(status.from).toLocaleString()}.
            {mysql && status.through && (
              <>
                {" "}
                Logs archived through{" "}
                {new Date(status.through).toLocaleString()}.
              </>
            )}
          </p>
          <label htmlFor="pitr-target" className="text-sm font-medium">
            {mysql
              ? "Restore to before (local time)"
              : "Restore timestamp (local time)"}
          </label>
          <Input
            id="pitr-target"
            type="datetime-local"
            step={1}
            value={target}
            disabled={pending}
            onChange={(event) => setTarget(event.target.value)}
          />
          <div className="flex flex-wrap gap-2">
            {mysql && (
              <Button
                variant="outline"
                size="sm"
                disabled={pending}
                onClick={prepare}
                loading={pending && operation === "prepare"}
              >
                Archive new logs
              </Button>
            )}
            <Button
              variant="ghost"
              size="sm"
              disabled={pending}
              onClick={() => setRemoving(true)}
            >
              Remove baseline
            </Button>
          </div>
          {removing && (
            <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border bg-muted/30 p-4">
              <p className="text-sm">Remove this recovery baseline?</p>
              <div className="flex gap-2">
                <Button
                  variant="outline"
                  size="sm"
                  disabled={pending}
                  onClick={() => setRemoving(false)}
                >
                  Cancel
                </Button>
                <Button
                  variant="destructive"
                  size="sm"
                  disabled={pending}
                  onClick={remove}
                  loading={pending && operation === "remove"}
                >
                  Remove baseline
                </Button>
              </div>
            </div>
          )}
        </div>
      ) : (
        status && (
          <p className="text-sm text-muted-foreground">
            Create a baseline first. The source needs{" "}
            {mysql
              ? "row-based binary logging"
              : "WAL archiving and replication access"}
            .
          </p>
        )
      )}
      {pending && (
        <p role="status" className="text-sm text-muted-foreground">
          Working…
        </p>
      )}
    </RecoveryDialogLayout>
  );
}
