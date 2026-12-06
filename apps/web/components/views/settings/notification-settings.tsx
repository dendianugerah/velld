"use client";

import { useState } from "react";
import { Button } from "@cloudflare/kumo/components/button";
import { FormFieldGroup, FormFieldRow } from "@/components/ui/form-field";
import { Mail, Webhook } from "lucide-react";
import { useSettings } from "@/hooks/use-settings";
import { activeNotificationChanges } from "@/lib/notification-draft";
import type { UpdateSettingsRequest } from "@/types/settings";
import {
  SettingsCard,
  SettingsInput,
  SettingsSection,
  SettingsSwitch,
} from "./settings-section";

export function NotificationSettings() {
  const { settings, isLoading, error, refetch, updateSettings, isUpdating } =
    useSettings();
  const [changes, setChanges] = useState<UpdateSettingsRequest>({});
  const env = settings?.env_configured ?? {};
  const activeChanges = activeNotificationChanges(changes, {
    notify_email: !!settings?.notify_email,
    notify_webhook: !!settings?.notify_webhook,
  });

  const change = (patch: UpdateSettingsRequest) =>
    setChanges((prev) => ({ ...prev, ...patch }));
  const toggle =
    (field: "notify_email" | "notify_webhook") => (checked: boolean) =>
      void updateSettings({ [field]: checked }).catch(() => {});
  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (Object.keys(activeChanges).length)
      void updateSettings(activeChanges).then(
        () =>
          setChanges((previous) => {
            const remaining = { ...previous };
            for (const key of Object.keys(activeChanges))
              delete remaining[key as keyof UpdateSettingsRequest];
            return remaining;
          }),
        () => {},
      );
  };

  return (
    <SettingsSection
      id="notifications"
      title="Notifications"
      description="For failed backups and restore checks."
      isLoading={isLoading}
      error={error}
      onRetry={refetch}
    >
      {settings && (
        <form onSubmit={handleSubmit} className="space-y-6">
          <SettingsCard>
            <div className="space-y-3">
              <SettingsSwitch
                id="notify-email"
                label="Email"
                aria-label="Email notifications"
                icon={<Mail />}
                checked={settings.notify_email}
                disabled={isUpdating}
                onCheckedChange={toggle("notify_email")}
              />
              {settings.notify_email && (
                <div className="space-y-4 border-l pl-4 sm:ml-4 sm:pl-6">
                  <FormFieldGroup>
                    <SettingsInput
                      id="notification-email"
                      label="Email address"
                      env={env.email}
                      type="email"
                      placeholder="your@email.com"
                      value={changes.email ?? settings.email ?? ""}
                      disabled={isUpdating || env.email}
                      onChange={(e) => change({ email: e.target.value })}
                    />
                    <FormFieldRow>
                      <SettingsInput
                        id="smtp-host"
                        label="SMTP host"
                        env={env.smtp_host}
                        placeholder="smtp.gmail.com"
                        value={changes.smtp_host ?? settings.smtp_host ?? ""}
                        disabled={isUpdating || env.smtp_host}
                        onChange={(e) => change({ smtp_host: e.target.value })}
                      />
                      <SettingsInput
                        id="smtp-port"
                        label="SMTP port"
                        env={env.smtp_port}
                        type="number"
                        required
                        min={1}
                        max={65535}
                        step={1}
                        placeholder="587"
                        value={
                          changes.smtp_port !== undefined
                            ? String(changes.smtp_port || "")
                            : String(settings.smtp_port || "")
                        }
                        disabled={isUpdating || env.smtp_port}
                        onChange={(e) =>
                          change({ smtp_port: Number(e.target.value) })
                        }
                      />
                    </FormFieldRow>
                    <SettingsInput
                      id="smtp-username"
                      label="SMTP username"
                      env={env.smtp_username}
                      placeholder="username"
                      value={
                        changes.smtp_username ?? settings.smtp_username ?? ""
                      }
                      disabled={isUpdating || env.smtp_username}
                      onChange={(e) =>
                        change({ smtp_username: e.target.value })
                      }
                    />
                    <SettingsInput
                      id="smtp-password"
                      label="SMTP password"
                      env={env.smtp_password}
                      hint="Leave empty to keep the saved password."
                      type="password"
                      autoComplete="new-password"
                      value={changes.smtp_password ?? ""}
                      disabled={isUpdating || env.smtp_password}
                      onChange={(e) =>
                        change({ smtp_password: e.target.value })
                      }
                    />
                  </FormFieldGroup>
                </div>
              )}
            </div>

            <div className="space-y-3 border-t pt-6">
              <SettingsSwitch
                id="notify-webhook"
                label="Webhook"
                aria-label="Webhook notifications"
                icon={<Webhook />}
                checked={settings.notify_webhook}
                disabled={isUpdating}
                onCheckedChange={toggle("notify_webhook")}
              />
              {settings.notify_webhook && (
                <div className="border-l pl-4 sm:ml-4 sm:pl-6">
                  <SettingsInput
                    id="notification-webhook"
                    label="Webhook URL"
                    type="url"
                    placeholder="https://hooks.slack.com/services/..."
                    value={changes.webhook_url ?? settings.webhook_url ?? ""}
                    disabled={isUpdating || env.webhook_url}
                    env={env.webhook_url}
                    onChange={(e) => change({ webhook_url: e.target.value })}
                  />
                </div>
              )}
            </div>
          </SettingsCard>
          {Object.keys(activeChanges).length > 0 && (
            <div className="flex justify-end">
              <Button type="submit" variant="primary" loading={isUpdating}>
                {isUpdating ? "Saving…" : "Save changes"}
              </Button>
            </div>
          )}
        </form>
      )}
    </SettingsSection>
  );
}
