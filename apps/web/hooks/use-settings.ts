import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { getUserSettings, updateUserSettings } from "@/lib/api/settings";
import { useToast } from "@/hooks/use-toast";
import { UpdateSettingsRequest } from "@/types/settings";

export function useSettings() {
  const { toast } = useToast();
  const queryClient = useQueryClient();

  const { data, isLoading, error } = useQuery({
    queryKey: ["settings"],
    queryFn: getUserSettings,
  });

  const mutation = useMutation({
    mutationFn: updateUserSettings,
    onSuccess: async () => {
      await queryClient.invalidateQueries({ queryKey: ["settings"] });
      toast({
        title: "Settings saved",
      });
    },
    onError: (error) => {
      toast({
        title: "Error",
        description:
          error instanceof Error ? error.message : "Failed to update settings",
        variant: "destructive",
      });
    },
  });

  return {
    settings: data?.data,
    isLoading,
    error,
    refetch: () => queryClient.invalidateQueries({ queryKey: ["settings"] }),
    updateSettings: (data: UpdateSettingsRequest) => mutation.mutateAsync(data),
    isUpdating: mutation.isPending,
  };
}
