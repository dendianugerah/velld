import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { getBackups, saveBackup, scheduleBackup, disableBackupSchedule, updateSchedule, downloadBackup, restoreBackup, deleteBackup, type GetBackupsParams, type UpdateScheduleParams } from "@/lib/api/backups";
import { useToast } from "@/hooks/use-toast";
import { useState } from 'react';

const backupAndConnectionKeys = ['backups', 'connections'] as const;

export function useBackup(options?: GetBackupsParams, enabled = true) {
  const queryClient = useQueryClient();
  const { toast } = useToast();

  const [page, setPage] = useState(1);
  const [limit] = useState(10);
  const [search, setSearch] = useState('');

  const params = { page, limit, search, ...options };
  const { data, isLoading, error, refetch, isFetching, isPlaceholderData } = useQuery({
    queryKey: ['backups', params],
    queryFn: () => getBackups(params),
    enabled,
    placeholderData: (previousData) => previousData,
    refetchInterval: 30000,
    refetchIntervalInBackground: false,
  });

  function showError(error: Error, fallback: string) {
    toast({ title: "Error", description: error.message || fallback, variant: "destructive" });
  }

  function mutationOptions<T>(
    run: (variables: T) => Promise<void>,
    success: string,
    failure: string,
    invalidationKeys: readonly string[] = [],
  ) {
    return {
      mutationFn: async (variables: T) => {
        await run(variables);
      },
      onSuccess: () => {
        for (const key of invalidationKeys) queryClient.invalidateQueries({ queryKey: [key] });
        toast({ title: "Success", description: success });
      },
      onError: (error: Error) => showError(error, failure),
    };
  }

  const { mutate: createBackup, isPending: isCreating, variables: creatingConnectionId } = useMutation(mutationOptions(
    saveBackup, "Backup started successfully", "Failed to start backup", backupAndConnectionKeys,
  ));
  const { mutate: createSchedule, isPending: isScheduling } = useMutation(mutationOptions(
    scheduleBackup, "Backup schedule created successfully", "Failed to create backup schedule", backupAndConnectionKeys,
  ));
  const { mutate: updateExistingSchedule, isPending: isUpdating } = useMutation(mutationOptions(
    ({ connectionId, params }: { connectionId: string; params: UpdateScheduleParams }) => updateSchedule(connectionId, params),
    "Backup schedule updated successfully", "Failed to update backup schedule", backupAndConnectionKeys,
  ));
  const { mutate: disableSchedule, isPending: isDisabling } = useMutation(mutationOptions(
    disableBackupSchedule, "Backup schedule disabled successfully", "Failed to disable backup schedule", backupAndConnectionKeys,
  ));

  const { mutate: downloadBackupFile, isPending: isDownloading, variables: downloadingBackup } = useMutation({
    mutationFn: async (backup: { id: string, path: string }) => {
      const blob = await downloadBackup(backup.id);
      const url = window.URL.createObjectURL(blob);
      const a = document.createElement('a');
      a.href = url;
      
      const filename = backup.path.split(/[\\/]/).pop() || `backup-${backup.id}.sql`;
      a.download = filename;
      document.body.appendChild(a);
      a.click();
      window.URL.revokeObjectURL(url);
      a.remove();
    },
    onError: (error) => showError(error, "Failed to download backup"),
  });

  const { mutate: restoreBackupToDatabase, isPending: isRestoring } = useMutation(mutationOptions(
    ({ backupId, connectionId }: { backupId: string; connectionId: string }) =>
      restoreBackup({ backup_id: backupId, connection_id: connectionId }),
    "Backup restored successfully to the target database", "Failed to restore backup",
  ));
  const { mutate: deleteBackupById, isPending: isDeleting } = useMutation(mutationOptions(
    deleteBackup, "Backup deleted successfully", "Failed to delete backup", ['backups'],
  ));

  return {
    createBackup,
    isCreating,
    creatingConnectionId,
    createSchedule,
    isScheduling,
    updateExistingSchedule,
    isUpdating,
    disableSchedule,
    isDisabling,
    downloadBackupFile,
    isDownloading,
    downloadingBackupId: downloadingBackup?.id,
    restoreBackupToDatabase,
    isRestoring,
    deleteBackupById,
    isDeleting,
    backups: data?.data,
    invalidRows: data?.invalidRows ?? 0,
    pagination: data?.pagination,
    isLoading,
    error,
    refetch,
    isFetching,
    isPlaceholderData,
    page,
    setPage,
    search,
    setSearch,
  };
}