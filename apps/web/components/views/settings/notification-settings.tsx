"use client";

import { useState } from "react";
import { Button } from "@cloudflare/kumo/components/button";
import { FormFieldGroup, FormFieldRow } from "@/components/ui/form-field";
import { Mail, Webhook } from "lucide-react";
import { useSettings } from "@/hooks/use-settings";
import type { UpdateSettingsRequest } from "@/types/settings";
import { SettingsCard, SettingsInput, SettingsSection, SettingsSwitch } from "./settings-section";

export function NotificationSettings() {
  const { settings, isLoading, error, updateSettings, isUpdating } = useSettings();
  const [changes, setChanges] = useState<UpdateSettingsRequest>({});
  const env = settings?.env_configured ?? {};

  const change = (patch: UpdateSettingsRequest) => setChanges((prev) => ({ ...prev, ...patch }));
  const toggle = (field: "notify_email" | "notify_webhook") => (checked: boolean) => void updateSettings({ [field]: checked }).catch(() => {});
  const handleSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    if (Object.keys(changes).length) void updateSettings(changes).then(() => setChanges({}), () => {});
  };

  return <SettingsSection id="notifications" title="Notifications" description="Failed backups and restore checks. Switches save immediately." isLoading={isLoading} error={error}>
    {settings && <form onSubmit={handleSubmit} className="space-y-6">
      <SettingsCard>
        <div className="space-y-3">
          <SettingsSwitch id="notify-email" label="Email" aria-label="Email notifications" icon={<Mail />} checked={settings.notify_email} disabled={isUpdating} onCheckedChange={toggle("notify_email")} />
          {settings.notify_email && <div className="space-y-4 border-l pl-4 sm:ml-4 sm:pl-6">
            <FormFieldGroup>
              <SettingsInput id="notification-email" label="Email Address" env={env.email} type="email" placeholder="your@email.com" defaultValue={settings.email || ""} onChange={(e) => change({ email: e.target.value })} />
              <FormFieldRow>
                <SettingsInput id="smtp-host" label="SMTP Host" env={env.smtp_host} placeholder="smtp.gmail.com" defaultValue={settings.smtp_host || ""} onChange={(e) => change({ smtp_host: e.target.value })} />
                <SettingsInput id="smtp-port" label="SMTP Port" env={env.smtp_port} type="number" placeholder="587" defaultValue={settings.smtp_port?.toString() || ""} onChange={(e) => change({ smtp_port: parseInt(e.target.value) })} />
              </FormFieldRow>
              <SettingsInput id="smtp-username" label="SMTP Username" env={env.smtp_username} placeholder="username" defaultValue={settings.smtp_username} onChange={(e) => change({ smtp_username: e.target.value })} />
              <SettingsInput id="smtp-password" label="SMTP Password" env={env.smtp_password} hint="Leave empty to keep current password" type="password" placeholder="••••••••" onChange={(e) => change({ smtp_password: e.target.value })} />
            </FormFieldGroup>
          </div>}
        </div>

        <div className="space-y-3 border-t pt-6">
          <SettingsSwitch id="notify-webhook" label="Webhook" aria-label="Webhook notifications" icon={<Webhook />} checked={settings.notify_webhook} disabled={isUpdating} onCheckedChange={toggle("notify_webhook")} />
          {settings.notify_webhook && <div className="border-l pl-4 sm:ml-4 sm:pl-6">
            <SettingsInput id="notification-webhook" label="Webhook URL" hint="Supports Slack, Discord, and custom webhooks" placeholder="https://hooks.slack.com/services/..." defaultValue={settings.webhook_url} onChange={(e) => change({ webhook_url: e.target.value })} />
          </div>}
        </div>
      </SettingsCard>
      {Object.keys(changes).length > 0 && <div className="flex justify-end">
        <Button type="submit" variant="primary" loading={isUpdating}>{isUpdating ? "Saving…" : "Save changes"}</Button>
      </div>}
    </form>}
  </SettingsSection>;
}
