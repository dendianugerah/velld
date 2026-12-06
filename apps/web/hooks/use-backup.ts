import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { getBackups, saveBackup, scheduleBackup, disableBackupSchedule, updateSchedule, downloadBackup, restoreBackup, deleteBackup, type GetBackupsParams } from "@/lib/api/backups";
import { useToast } from "@/hooks/use-toast";
import { useState } from 'react';

export interface ScheduleBackupParams {
  connection_id: string;
  cron_schedule: string;
  retention_days: number;
}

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

  const { mutate: createBackup, isPending: isCreating } = useMutation({
    mutationFn: async (connectionId: string) => {
      await saveBackup(connectionId);
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['backups']});
      queryClient.invalidateQueries({ queryKey: ['connections']});
      toast({
        title: "Success",
        description: "Backup started successfully",
      });
    },
    onError: (error) => {
      toast({
        title: "Error",
        description: error.message || "Failed to start backup",
        variant: "destructive",
      });
    },
  });

  const { mutate: createSchedule, isPending: isScheduling } = useMutation({
    mutationFn: async (params: ScheduleBackupParams) => {
      await scheduleBackup(params);
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['backups']});
      queryClient.invalidateQueries({ queryKey: ['connections']});
      toast({
        title: "Success",
        description: "Backup schedule created successfully",
      });
    },
    onError: (error) => {
      toast({
        title: "Error",
        description: error.message || "Failed to create backup schedule",
        variant: "destructive",
      });
    },
  });

  const { mutate: updateExistingSchedule, isPending: isUpdating } = useMutation({
    mutationFn: async ({ connectionId, params }: { connectionId: string; params: Omit<ScheduleBackupParams, 'connection_id'> }) => {
      await updateSchedule(connectionId, params);
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['backups']});
      queryClient.invalidateQueries({ queryKey: ['connections']});
      toast({
        title: "Success",
        description: "Backup schedule updated successfully",
      });
    },
    onError: (error) => {
      toast({
        title: "Error",
        description: error.message || "Failed to update backup schedule",
        variant: "destructive",
      });
    },
  });

  const { mutate: disableSchedule, isPending: isDisabling } = useMutation({
    mutationFn: async (connectionId: string) => {
      await disableBackupSchedule(connectionId);
    },
    onSuccess: () => {
      queryClient.invalidateQueries({
        queryKey: ['backups'],
      });
      queryClient.invalidateQueries({
        queryKey: ['connections'],
      });
      toast({
        title: "Success",
        description: "Backup schedule disabled successfully",
      });
    },
    onError: (error) => {
      toast({
        title: "Error",
        description: error.message || "Failed to disable backup schedule",
        variant: "destructive",
      });
    },
  });

  const { mutate: downloadBackupFile, isPending: isDownloading } = useMutation({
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
    onError: (error) => {
      toast({
        title: "Error",
        description: error.message || "Failed to download backup",
        variant: "destructive",
      });
    },
  });

  const { mutate: restoreBackupToDatabase, isPending: isRestoring } = useMutation({
    mutationFn: async (params: { backupId: string; connectionId: string }) => {
      await restoreBackup({ backup_id: params.backupId, connection_id: params.connectionId });
    },
    onSuccess: () => {
      toast({
        title: "Success",
        description: "Backup restored successfully to the target database",
      });
    },
    onError: (error) => {
      toast({
        title: "Error",
        description: error.message || "Failed to restore backup",
        variant: "destructive",
      });
    },
  });

  const { mutate: deleteBackupById, isPending: isDeleting } = useMutation({
    mutationFn: async (backupId: string) => {
      await deleteBackup(backupId);
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['backups'] });
      toast({
        title: "Success",
        description: "Backup deleted successfully",
      });
    },
    onError: (error) => {
      toast({
        title: "Error",
        description: error.message || "Failed to delete backup",
        variant: "destructive",
      });
    },
  });

  return {
    createBackup,
    isCreating,
    createSchedule,
    isScheduling,
    updateExistingSchedule,
    isUpdating,
    disableSchedule,
    isDisabling,
    downloadBackupFile,
    isDownloading,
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