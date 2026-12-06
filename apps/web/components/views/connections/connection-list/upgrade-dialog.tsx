"use client";

import { useState } from "react";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  getConnectionUpgradeInfo,
  upgradeConnectionContainer,
  type UpgradeResult,
} from "@/lib/api/connections";
import type { Connection } from "@/types/connection";
import { RecoveryAlert, RecoveryDialogLayout, useInitialRecoveryData, useRecoveryRequest } from "../../recovery-helpers";

const placeholderByType: Record<string, string> = {
  postgresql: "postgres:16-alpine",
  mysql: "mysql:8.4",
  mariadb: "mariadb:11.4",
  mongodb: "mongo:7.0",
};
const heading = {
  title: "Safe upgrades",
  helpLabel: "About safe upgrades",
  help: "Velld takes a snapshot, replaces the Docker container, checks its data, and attempts a rollback if the upgrade fails.",
  notice: "Upgrading interrupts the live database.",
};

export function UpgradeDialog({
  connection,
  onClose = () => {},
  inline = false,
}: {
  connection: Connection;
  onClose?: () => void;
  inline?: boolean;
}) {
  const [targetImage, setTargetImage] = useState("");
  const { pending, error, setError, run } = useRecoveryRequest(connection.id);
  const [result, setResult] = useState<UpgradeResult | null>(null);

  const { data: info, loading: loadingInfo } = useInitialRecoveryData(
    connection.id, getConnectionUpgradeInfo, setError, "Couldn’t inspect the Docker container.",
  );

  const nextImage = targetImage.trim();
  function runUpgrade() {
    if (!nextImage) return;
    setResult(null);
    return run("Couldn’t upgrade the database container.",
      signal => upgradeConnectionContainer(connection.id, nextImage, signal),
      setResult);
  }

  return (
    <RecoveryDialogLayout
      inline={inline}
      onClose={onClose}
      heading={heading}
      dialogTitle={`Upgrade ${connection.name}`}
      description="Takes a backup snapshot, replaces the container with the target image, verifies data health, and rolls back automatically on failure."
      closeDisabled={pending}
      finished={!!result}
      actions={info?.supported && !result && (
        <Button onClick={runUpgrade} disabled={pending || !nextImage} loading={pending}>
          {pending ? "Upgrading…" : "Upgrade safely"}
        </Button>
      )}
    >
      {loadingInfo ? (
        <p className="text-sm text-muted-foreground">
          Checking Docker container…
        </p>
      ) : info?.supported ? (
        <div className="space-y-3">
          <div className="rounded-md border bg-muted/40 px-3 py-2 text-xs">
            <span className="text-muted-foreground">Current:</span>{" "}
            <span className="font-mono">{info.current_image}</span>{" "}
            <span className="text-muted-foreground">
              ({info.container_name})
            </span>
          </div>
          {!result && (
            <div className="space-y-1.5">
              <label htmlFor="upgrade-target-image" className="text-sm font-medium">
                Target image
              </label>
              <Input
                id="upgrade-target-image"
                className="font-mono"
                placeholder={
                  placeholderByType[connection.type] ?? "postgres:16-alpine"
                }
                value={targetImage}
                onChange={(e) => setTargetImage(e.target.value)}
                disabled={pending}
              />
            </div>
          )}
        </div>
      ) : (
        <p className="text-sm text-muted-foreground">
          {info?.hint ||
            "No matching Docker container found for this connection."}
        </p>
      )}

      {error && <RecoveryAlert>{error}</RecoveryAlert>}
      {result && (
        <div role="status" className="space-y-1 rounded-md border p-3 text-xs">
          <p className="font-medium">
            {result.rolled_back
              ? `Rolled back to ${result.previous_image}${result.rollback_verified ? " (verified healthy)" : ""}`
              : `Upgraded to ${result.target_image}`}
          </p>
          {result.health_check && (
            <p className="text-muted-foreground">{result.health_check}</p>
          )}
          {result.error && <p className="text-destructive">{result.error}</p>}
        </div>
      )}

    </RecoveryDialogLayout>
  );
}
