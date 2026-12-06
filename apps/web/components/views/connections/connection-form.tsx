"use client";

import { useState, type ChangeEvent } from "react";
import { Button } from "@cloudflare/kumo/components/button";
import { Select } from "@cloudflare/kumo/components/select";
import { LayerCard } from "@cloudflare/kumo/components/layer-card";
import { ChevronDown, Link2 } from "lucide-react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { FormField as Field } from "@/components/ui/form-field";
import { Label } from "@/components/ui/label";
import { SegmentedControl } from "@/components/ui/segmented-control";
import { Switch } from "@/components/ui/switch";
import { useToast } from "@/hooks/use-toast";
import {
  testConnection,
  saveConnection,
  updateConnection,
} from "@/lib/api/connections";
import {
  connectionError,
  connectionFormValues,
  connectionPorts,
  connectionPayload,
} from "@/lib/connection-form";
import { typeLabels, type DatabaseType } from "@/types/base";
import type { Connection, ConnectionForm as Values } from "@/types/connection";
import { ConnectionInput } from "./connection-input";

type TextKey = {
  [K in keyof Values]-?: string extends Values[K] ? K : never;
}[keyof Values];

export function ConnectionForm({
  connection,
  initialType,
  onSuccess,
  onCancel,
}: {
  connection?: Connection;
  initialType?: DatabaseType;
  onSuccess?: (id: string) => void;
  onCancel?: () => void;
}) {
  const [values, setValues] = useState(() => ({
    ...connectionFormValues(connection),
    ...(initialType && {
      type: initialType,
      port: connectionPorts[initialType],
    }),
  }));
  const [editMethod, setEditMethod] = useState<"manual" | "url">("manual");
  const isD1 = values.type === "d1";
  const isSQLite = values.type === "sqlite";
  const isMongo = values.type === "mongodb";
  const method = isD1 || isSQLite ? "manual" : editMethod;
  const fixedEngine =
    connection?.type === "d1" || connection?.type === "sqlite";
  const engines = Object.entries(typeLabels).filter(
    ([type]) =>
      !connection ||
      (fixedEngine
        ? type === connection.type
        : type !== "d1" && type !== "sqlite"),
  );
  const [url, setUrl] = useState("");
  const [error, setError] = useState("");
  const [auth, setAuth] = useState<"password" | "key">(
    connection?.ssh_private_key ? "key" : "password",
  );
  const queryClient = useQueryClient();
  const { toast } = useToast();
  const set = <K extends keyof Values>(key: K, value: Values[K]) =>
    setValues((previous) => ({ ...previous, [key]: value }));
  const text = (key: TextKey) => ({
    value: values[key] ?? "",
    onChange: (event: ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) =>
      set(key, event.target.value),
  });
  const port = (key: "port" | "ssh_port") => ({
    type: "number",
    min: 1,
    max: 65535,
    required: true,
    value: values[key] || "",
    onChange: (event: ChangeEvent<HTMLInputElement>) =>
      set(key, event.target.valueAsNumber),
  });
  const save = useMutation({
    mutationFn: async (data: Values) => {
      if (data.type !== "d1") await testConnection(data);
      return connection
        ? updateConnection({ ...data, id: connection.id })
        : saveConnection(data);
    },
    onSuccess: (result) => {
      queryClient.invalidateQueries({ queryKey: ["connections"] });
      if (connection)
        queryClient.invalidateQueries({
          queryKey: ["connection", connection.id],
        });
      toast({
        title: connection ? "Connection updated" : "Connection added",
      });
      onSuccess?.(connection?.id ?? result.id);
    },
    onError: (err) => setError(connectionError(err)),
  });

  function submit(event: React.FormEvent) {
    event.preventDefault();
    setError("");
    try {
      save.mutate(
        connectionPayload(values, auth, method === "url" ? url : undefined),
      );
    } catch (err) {
      setError(connectionError(err));
    }
  }

  return (
    <form onSubmit={submit} className="max-w-[720px] space-y-6">
      <fieldset
        disabled={save.isPending}
        className="min-w-0 space-y-5 disabled:opacity-70"
      >
        <div className="max-w-lg">
          <ConnectionInput
            id="connection-name"
            label="Name"
            required
            autoComplete="off"
            placeholder="e.g. Production database"
            {...text("name")}
          />
        </div>
        <LayerCard className="form-surface p-5 shadow-none sm:p-6">
          <section aria-label="Connection details" className="space-y-5">
            {connection && !isD1 && !isSQLite && (
              <SegmentedControl
                label="Connection input method"
                value={method}
                onChange={(value) => {
                  setEditMethod(value);
                  setError("");
                }}
                options={[
                  { value: "manual", label: "Fields" },
                  { value: "url", label: "Connection URL", icon: Link2 },
                ]}
              />
            )}
            {method === "url" ? (
              <ConnectionInput
                id="connection-url"
                label="Connection URL"
                type="password"
                required
                autoComplete="off"
                spellCheck={false}
                placeholder="postgres://user:password@host:5432/database"
                value={url}
                onChange={(event) => setUrl(event.target.value)}
              />
            ) : (
              <>
                {!initialType && (
                  <Field id="connection-engine" label="Database engine">
                    <Select
                      id="connection-engine"
                      aria-label="Database engine"
                      value={values.type}
                      onValueChange={(value) => {
                        if (!value) return;
                        const type = value as DatabaseType;
                        setValues((previous) => ({
                          ...previous,
                          type,
                          port: connectionPorts[type],
                        }));
                      }}
                      items={Object.fromEntries(engines)}
                      className="w-full"
                    >
                      {engines.map(([type, label]) => (
                        <Select.Option key={type} value={type}>
                          {label}
                        </Select.Option>
                      ))}
                    </Select>
                  </Field>
                )}
                {isSQLite ? (
                  <ConnectionInput
                    id="sqlite-path"
                    label="File path"
                    required
                    autoComplete="off"
                    spellCheck={false}
                    placeholder="/path/to/database.db"
                    {...text("database")}
                  />
                ) : isD1 ? (
                  <>
                    <ConnectionInput
                      id="d1-account-id"
                      label="Cloudflare account ID"
                      required
                      autoComplete="off"
                      spellCheck={false}
                      {...text("d1_account_id")}
                    />
                    <ConnectionInput
                      id="d1-database-id"
                      label="D1 database ID"
                      required
                      autoComplete="off"
                      spellCheck={false}
                      {...text("d1_database_id")}
                    />
                    <ConnectionInput
                      id="d1-api-token"
                      label={
                        connection ? "New API token (optional)" : "API token"
                      }
                      type="password"
                      required={!connection}
                      autoComplete="new-password"
                      {...text("d1_api_token")}
                    />
                  </>
                ) : (
                  <>
                    <div className="grid gap-5 sm:grid-cols-[minmax(0,1fr)_140px]">
                      <ConnectionInput
                        id="connection-host"
                        label="Host"
                        required
                        autoComplete="off"
                        placeholder="db.example.com"
                        {...text("host")}
                      />
                      <ConnectionInput
                        id="connection-port"
                        label="Port"
                        {...port("port")}
                      />
                    </div>
                    <div className="grid gap-5 sm:grid-cols-2">
                      <ConnectionInput
                        id="connection-username"
                        label={isMongo ? "Username (optional)" : "Username"}
                        required={!isMongo}
                        autoComplete="off"
                        {...text("username")}
                      />
                      <ConnectionInput
                        id="connection-password"
                        label={isMongo ? "Password (optional)" : "Password"}
                        type="password"
                        autoComplete="new-password"
                        {...text("password")}
                      />
                    </div>
                    <ConnectionInput
                      id="connection-database"
                      label="Database (optional)"
                      placeholder={
                        values.type === "postgresql"
                          ? "postgres"
                          : isMongo
                            ? "admin"
                            : "Leave empty to discover databases"
                      }
                      {...text("database")}
                    />
                    {isMongo && (
                      <ConnectionInput
                        id="mongo-auth-source"
                        label="Authentication database (optional)"
                        placeholder="admin"
                        {...text("mongo_auth_source")}
                      />
                    )}
                    <div className="flex items-center justify-between gap-5 border-t pt-5">
                      <Label htmlFor="connection-ssl">Use TLS</Label>
                      <Switch
                        id="connection-ssl"
                        aria-label="Use TLS"
                        checked={values.ssl}
                        onCheckedChange={(value) => set("ssl", value)}
                      />
                    </div>
                  </>
                )}
              </>
            )}
          </section>
          {!isSQLite && !isD1 && (
            <details
              className="group mt-6 rounded-lg border"
              open={values.ssh_enabled || undefined}
            >
              <summary className="flex cursor-pointer list-none items-center gap-3 rounded-lg px-4 py-3 text-sm font-medium focus-visible:outline focus-visible:outline-2 focus-visible:outline-ring">
                SSH tunnel{" "}
                {values.ssh_enabled && (
                  <span className="text-xs font-normal text-muted-foreground">
                    On
                  </span>
                )}
                <ChevronDown
                  className="ms-auto h-4 w-4 text-muted-foreground group-open:rotate-180"
                  aria-hidden="true"
                />
              </summary>
              <div className="space-y-5 border-t p-4 sm:p-5">
                <div className="flex items-center justify-between gap-5">
                  <Label htmlFor="ssh-enabled">Connect through SSH</Label>
                  <Switch
                    id="ssh-enabled"
                    aria-label="Connect through SSH"
                    checked={values.ssh_enabled}
                    onCheckedChange={(value) => set("ssh_enabled", value)}
                  />
                </div>
                {values.ssh_enabled && (
                  <>
                    <div className="grid gap-5 sm:grid-cols-[minmax(0,1fr)_140px]">
                      <ConnectionInput
                        id="ssh-host"
                        label="SSH host"
                        required
                        {...text("ssh_host")}
                      />
                      <ConnectionInput
                        id="ssh-port"
                        label="SSH port"
                        {...port("ssh_port")}
                      />
                    </div>
                    <ConnectionInput
                      id="ssh-user"
                      label="SSH username"
                      required
                      autoComplete="off"
                      {...text("ssh_username")}
                    />
                    <Field id="ssh-auth" label="Authentication">
                      <Select
                        id="ssh-auth"
                        aria-label="Authentication"
                        value={auth}
                        onValueChange={(value) => {
                          const next = value as "password" | "key";
                          setAuth(next);
                          setValues((previous) => ({
                            ...previous,
                            ssh_password:
                              next === "key" ? "" : previous.ssh_password,
                            ssh_private_key:
                              next === "password"
                                ? ""
                                : previous.ssh_private_key,
                          }));
                        }}
                        items={{ password: "Password", key: "Private key" }}
                        className="w-full"
                      >
                        <Select.Option value="password">Password</Select.Option>
                        <Select.Option value="key">Private key</Select.Option>
                      </Select>
                    </Field>
                    {auth === "password" ? (
                      <ConnectionInput
                        id="ssh-password"
                        label="SSH password"
                        required
                        type="password"
                        autoComplete="new-password"
                        {...text("ssh_password")}
                      />
                    ) : (
                      <Field id="ssh-key" label="SSH private key">
                        <textarea
                          id="ssh-key"
                          required
                          rows={6}
                          spellCheck={false}
                          {...text("ssh_private_key")}
                          className="w-full rounded-lg border border-input bg-card p-3 font-mono text-xs focus-visible:outline focus-visible:outline-2 focus-visible:outline-ring"
                        />
                      </Field>
                    )}
                  </>
                )}
              </div>
            </details>
          )}
        </LayerCard>
      </fieldset>
      {error && (
        <p
          role="alert"
          className="rounded-lg border border-destructive/20 bg-destructive/5 p-4 text-sm text-destructive"
        >
          {error}
        </p>
      )}
      <div className="flex flex-wrap justify-end gap-3">
        <Button
          type="button"
          variant="secondary"
          onClick={onCancel}
          disabled={save.isPending}
        >
          Cancel
        </Button>
        <Button type="submit" variant="primary" disabled={save.isPending}>
          {save.isPending
            ? "Testing and saving…"
            : connection
              ? "Save changes"
              : "Add connection"}
        </Button>
      </div>
    </form>
  );
}
