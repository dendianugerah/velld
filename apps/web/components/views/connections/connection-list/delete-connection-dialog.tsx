"use client";

import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Button } from "@/components/ui/button";
import { Switch } from "@/components/ui/switch";
import { Label } from "@/components/ui/label";
import { AlertCircle, Cloud } from "lucide-react";
import { useConnections } from "@/hooks/use-connections";
import { useSettings } from "@/hooks/use-settings";
import type { Connection } from "@/types/connection";
import { useEffect, useState, type ComponentProps } from "react";
import { typeLabels } from "@/types/base";

interface DeleteConnectionDialogProps {
  connection: Connection | null;
  onClose: () => void;
  onDeleted?: () => void;
  onCloseAutoFocus?: ComponentProps<typeof DialogContent>["onCloseAutoFocus"];
}

export function DeleteConnectionDialog({
  connection,
  onClose,
  onDeleted,
  onCloseAutoFocus,
}: DeleteConnectionDialogProps) {
  const { removeConnection, isDeleting } = useConnections();
  const { settings } = useSettings();
  const [cleanupS3, setCleanupS3] = useState(false);
  useEffect(() => {
    setCleanupS3(false);
  }, [connection?.id]);

  const handleDelete = () => {
    if (connection) {
      removeConnection(
        { id: connection.id, cleanupS3 },
        {
          onSuccess: () => {
            onClose();
            onDeleted?.();
          },
        },
      );
    }
  };

  return (
    <Dialog
      open={!!connection}
      onOpenChange={() => {
        if (!isDeleting) onClose();
      }}
    >
      <DialogContent onCloseAutoFocus={onCloseAutoFocus}>
        <DialogHeader>
          <DialogTitle className="flex items-center gap-2">
            <AlertCircle className="h-5 w-5 text-destructive" />
            Delete connection
          </DialogTitle>
          <DialogDescription>
            This also removes its backup schedules.
          </DialogDescription>
        </DialogHeader>

        {connection && (
          <div className="py-4 space-y-4">
            <div className="min-w-0 rounded-xl border bg-muted/30 p-4">
              <p className="break-words text-sm font-medium">
                {connection.name}
              </p>
              <p className="mt-1 text-xs text-muted-foreground">
                {typeLabels[connection.type] ?? connection.type}
              </p>
            </div>

            {settings?.s3_enabled && (
              <div className="flex items-center justify-between rounded-lg border p-4 bg-muted/50">
                <div className="space-y-0.5">
                  <Label
                    htmlFor="cleanup-s3"
                    className="text-sm font-medium flex items-center gap-2"
                  >
                    <Cloud className="h-4 w-4" />
                    Also delete object-storage backups
                  </Label>
                </div>
                <Switch
                  id="cleanup-s3"
                  aria-label="Also delete object-storage backups"
                  checked={cleanupS3}
                  onCheckedChange={(checked) => setCleanupS3(checked)}
                />
              </div>
            )}
          </div>
        )}

        <DialogFooter>
          <Button variant="outline" onClick={onClose} disabled={isDeleting}>
            Cancel
          </Button>
          <Button
            variant="destructive"
            onClick={handleDelete}
            loading={isDeleting}
          >
            {isDeleting ? "Deleting…" : "Delete connection"}
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
