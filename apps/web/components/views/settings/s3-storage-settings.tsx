"use client";

import { useState, useMemo } from "react";
import { Button } from "@/components/ui/button";
import { Select } from "@/components/ui/select";
import {
  FormField,
  FormFieldGroup,
  FormFieldRow,
} from "@/components/ui/form-field";
import { useSettings } from "@/hooks/use-settings";
import { testStorageConnection } from "@/lib/api/settings";
import type { StorageProvider, UserSettings } from "@/types/settings";
import {
  SettingsCard,
  SettingsInput,
  SettingsSection,
  SettingsSwitch,
} from "./settings-section";

const S3_PROVIDERS = [
  {
    value: "aws",
    label: "AWS S3",
    endpoint: "s3.amazonaws.com",
    region: "us-east-1",
    ssl: true,
  },
  {
    value: "minio",
    label: "MinIO",
    endpoint: "localhost:9000",
    region: "us-east-1",
    ssl: false,
  },
  {
    value: "backblaze",
    label: "Backblaze B2",
    endpoint: "s3.us-west-002.backblazeb2.com",
    region: "us-west-002",
    ssl: true,
  },
  {
    value: "scaleway",
    label: "Scaleway",
    endpoint: "s3.fr-par.scw.cloud",
    region: "fr-par",
    ssl: true,
  },
  {
    value: "storj",
    label: "Storj DCS",
    endpoint: "gateway.storjshare.io",
    region: "global",
    ssl: true,
  },
  {
    value: "digitalocean",
    label: "DigitalOcean Spaces",
    endpoint: "nyc3.digitaloceanspaces.com",
    region: "nyc3",
    ssl: true,
  },
  {
    value: "wasabi",
    label: "Wasabi",
    endpoint: "s3.wasabisys.com",
    region: "us-east-1",
    ssl: true,
  },
  { value: "custom", label: "Custom / Other" },
];
const providerItems = Object.fromEntries(
  S3_PROVIDERS.map((p) => [p.value, p.label]),
);

const formFrom = (s?: UserSettings) => ({
  s3_enabled: s?.s3_enabled || false,
  s3_provider: s?.s3_provider ?? ("s3" as StorageProvider),
  r2_account_id: s?.r2_account_id || "",
  s3_endpoint: s?.s3_endpoint || "",
  s3_region: s?.s3_region || "",
  s3_bucket: s?.s3_bucket || "",
  s3_access_key: s?.s3_access_key || "",
  s3_secret_key: "", // never prefill the saved secret
  s3_use_ssl: s?.s3_use_ssl ?? true,
  s3_path_prefix: s?.s3_path_prefix || "",
  s3_purge_local: s?.s3_purge_local || false,
});
type StorageForm = ReturnType<typeof formFrom>;
type TextKey =
  | "r2_account_id"
  | "s3_endpoint"
  | "s3_region"
  | "s3_bucket"
  | "s3_access_key"
  | "s3_secret_key"
  | "s3_path_prefix";

export function S3StorageSettings() {
  const { settings, isLoading, error, refetch, updateSettings, isUpdating } =
    useSettings();
  const [changes, setChanges] = useState<Partial<StorageForm>>({});
  const savedForm = useMemo(() => formFrom(settings), [settings]);
  const form = useMemo(
    () => ({ ...savedForm, ...changes }),
    [savedForm, changes],
  );
  const hasChanges = form.s3_enabled
    ? Object.entries(changes).some(
        ([key, value]) => value !== savedForm[key as keyof StorageForm],
      )
    : form.s3_enabled !== savedForm.s3_enabled;
  const [isTesting, setIsTesting] = useState(false);
  const [testResult, setTestResult] = useState<{
    form: StorageForm;
    error?: string;
  }>();
  const isR2 = form.s3_provider === "r2";
  const busy = isUpdating || isTesting;
  const canSubmit =
    form.s3_bucket.trim() &&
    (isR2 ? form.r2_account_id.trim() : form.s3_endpoint.trim());

  const update = (patch: Partial<StorageForm>) =>
    setChanges((prev) => ({ ...prev, ...patch }));
  const text = (key: TextKey) => ({
    id: key.replace(/_/g, "-"),
    value: form[key],
    onChange: (e: React.ChangeEvent<HTMLInputElement>) =>
      update({ [key]: e.target.value }),
  });
  const request = () =>
    form.s3_enabled
      ? {
          ...form,
          s3_secret_key: form.s3_secret_key || undefined,
        }
      : { s3_enabled: false };

  const handleTest = async () => {
    setIsTesting(true);
    setTestResult(undefined);
    try {
      await testStorageConnection(request());
      setTestResult({ form });
    } catch (error) {
      setTestResult({
        form,
        error:
          error instanceof Error
            ? error.message
            : "Unable to test the storage connection.",
      });
    } finally {
      setIsTesting(false);
    }
  };

  const handleSave = () =>
    updateSettings(request()).then(
      () => setChanges({}),
      () => {},
    );

  const handleEnabled = (checked: boolean) => {
    update({ s3_enabled: checked });
  };

  return (
    <SettingsSection
      id="storage"
      title="Storage"
      isLoading={isLoading}
      error={error}
      onRetry={refetch}
    >
      <fieldset disabled={busy} className="min-w-0">
        <SettingsCard>
          <SettingsSwitch
            id="s3-enabled"
            label="Object storage"
            disabled={busy}
            checked={form.s3_enabled}
            onCheckedChange={handleEnabled}
          />

          {form.s3_enabled && (
            <>
              <FormFieldGroup>
                <FormField id="storage-provider" label="Storage provider">
                  <Select
                    id="storage-provider"
                    aria-label="Storage provider"
                    value={form.s3_provider}
                    onValueChange={(value) =>
                      value && update({ s3_provider: value as StorageProvider })
                    }
                    items={{ s3: "S3-compatible", r2: "Cloudflare R2" }}
                    className="w-full"
                  >
                    <Select.Option value="s3">S3-compatible</Select.Option>
                    <Select.Option value="r2">Cloudflare R2</Select.Option>
                  </Select>
                </FormField>
                {isR2 ? (
                  <SettingsInput
                    label="Cloudflare Account ID"
                    placeholder="32-character account ID"
                    {...text("r2_account_id")}
                  />
                ) : (
                  <>
                    <FormField id="provider" label="Provider preset">
                      <Select
                        id="provider"
                        aria-label="Provider preset"
                        onValueChange={(value) => {
                          const preset = S3_PROVIDERS.find(
                            (p) => p.value === value,
                          );
                          if (preset && "endpoint" in preset)
                            update({
                              s3_endpoint: preset.endpoint,
                              s3_region: preset.region,
                              s3_use_ssl: preset.ssl,
                            });
                        }}
                        items={providerItems}
                        placeholder="Select a provider or use custom"
                        className="w-full"
                      >
                        {S3_PROVIDERS.map((p) => (
                          <Select.Option key={p.value} value={p.value}>
                            {p.label}
                          </Select.Option>
                        ))}
                      </Select>
                    </FormField>
                    <FormFieldRow>
                      <SettingsInput
                        label="Endpoint"
                        hint="Enter the host without https://."
                        placeholder="s3.amazonaws.com"
                        {...text("s3_endpoint")}
                      />
                      <SettingsInput
                        label="Region"
                        placeholder="us-east-1"
                        {...text("s3_region")}
                      />
                    </FormFieldRow>
                  </>
                )}
                <SettingsInput
                  label="Bucket name"
                  placeholder="velld-backups"
                  {...text("s3_bucket")}
                />
                <FormFieldRow>
                  <SettingsInput
                    label="Access Key ID"
                    placeholder={isR2 ? undefined : "AKIAIOSFODNN7EXAMPLE"}
                    {...text("s3_access_key")}
                  />
                  <SettingsInput
                    label="Secret Access Key"
                    type="password"
                    placeholder="Leave blank to use the saved key"
                    {...text("s3_secret_key")}
                  />
                </FormFieldRow>
                <SettingsInput
                  label="Path prefix (optional)"
                  placeholder="backups/production"
                  {...text("s3_path_prefix")}
                />
              </FormFieldGroup>

              {!isR2 && (
                <SettingsSwitch
                  id="s3-use-ssl"
                  label="Use HTTPS"
                  className="border-t pt-5"
                  checked={form.s3_use_ssl}
                  onCheckedChange={(checked) => update({ s3_use_ssl: checked })}
                />
              )}
              <SettingsSwitch
                id="s3-purge-local"
                label="Delete local files after upload"
                description="Restores use the object-storage copy."
                className="border-t pt-5"
                checked={form.s3_purge_local}
                onCheckedChange={(checked) =>
                  update({ s3_purge_local: checked })
                }
              />
            </>
          )}
        </SettingsCard>
      </fieldset>

      {(form.s3_enabled || hasChanges) && (
        <div className="mt-6 space-y-4">
          {testResult?.form === form && (
            <p
              role={testResult.error ? "alert" : "status"}
              className={
                testResult.error
                  ? "text-sm text-destructive"
                  : "text-sm text-muted-foreground"
              }
            >
              {testResult.error
                ? `Connection failed: ${testResult.error}`
                : "Connection successful."}
            </p>
          )}
          <div className="flex flex-wrap justify-end gap-3">
            {form.s3_enabled && (
              <Button
                variant="secondary"
                onClick={handleTest}
                disabled={busy || !canSubmit}
                loading={isTesting}
              >
                {isTesting ? "Testing…" : "Test connection"}
              </Button>
            )}
            <Button
              variant="primary"
              onClick={handleSave}
              disabled={busy || !hasChanges || (form.s3_enabled && !canSubmit)}
              loading={isUpdating}
            >
              {isUpdating ? "Saving…" : "Save settings"}
            </Button>
          </div>
        </div>
      )}
    </SettingsSection>
  );
}
