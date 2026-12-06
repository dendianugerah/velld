import type { UpdateSettingsRequest, UserSettings } from "@/types/settings";

type NotificationDraft = Pick<
  UpdateSettingsRequest,
  | "email"
  | "smtp_host"
  | "smtp_port"
  | "smtp_username"
  | "smtp_password"
  | "webhook_url"
>;

// Keep disabled-channel drafts locally without submitting invisible fields.
export function activeNotificationChanges(
  draft: NotificationDraft,
  enabled: Pick<UserSettings, "notify_email" | "notify_webhook">,
): NotificationDraft {
  const { webhook_url, ...email } = draft;
  return {
    ...(enabled.notify_email ? email : {}),
    ...(enabled.notify_webhook && webhook_url !== undefined
      ? { webhook_url }
      : {}),
  };
}
