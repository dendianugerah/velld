"use client";

import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Button } from "@/components/ui/button";
import { Surface } from "@/components/ui/surface";
import { Select } from "@/components/ui/select";
import { FormField } from "@/components/ui/form-field";
import { SegmentedControl } from "@/components/ui/segmented-control";
import {
  discoverDockerDatabases,
  importDockerDatabase,
  saveConnection,
  testConnection,
  testDockerDatabase,
} from "@/lib/api/connections";
import { connectionError } from "@/lib/connection-form";
import { typeLabels, type DatabaseType } from "@/types/base";
import { ConnectionForm } from "./connection-form";
import { ConnectionInput } from "./connection-input";
import { DatabaseMark } from "@/components/ui/database-mark";
import { Check, Container, Link2, SlidersHorizontal } from "lucide-react";

const engines = { ...typeLabels, mysql: "MySQL / MariaDB" };

const placeholders: Partial<Record<DatabaseType, string>> = {
  postgresql: "postgresql://user:password@host/database",
  mysql: "mysql://user:password@host/database",
  mongodb: "mongodb://user:password@host/database",
};

export function AddConnectionForm({
  onSuccess,
  onCancel,
}: {
  onSuccess: (id: string) => void;
  onCancel: () => void;
}) {
  const [engine, setEngine] = useState<DatabaseType>("postgresql");
  const [method, setMethod] = useState<"url" | "docker" | "manual">("url");
  const [name, setName] = useState("");
  const [url, setUrl] = useState("");
  const [containerId, setContainerId] = useState("");
  const [database, setDatabase] = useState("");
  const [tested, setTested] = useState(false);
  const [error, setError] = useState("");
  const queryClient = useQueryClient();
  const isSQLite = engine === "sqlite";
  const usesPathOrUrl = isSQLite || method === "url";
  const isDocker = !isSQLite && method === "docker";
  const discovery = useQuery({
    queryKey: ["docker-databases"],
    queryFn: discoverDockerDatabases,
    enabled: isDocker && engine !== "d1",
    retry: false,
  });
  const containers =
    discovery.data?.containers.filter((item) => item.type === engine) ?? [];
  const container = containers.find((item) => item.id === containerId);
  const ready =
    !!name.trim() &&
    (usesPathOrUrl ? !!url.trim() : !!container && !!database.trim());
  const action = useMutation({
    mutationFn: async (save: boolean) => {
      if (isDocker) {
        const input = { name: name.trim(), database: database.trim() };
        if (save) return (await importDockerDatabase(containerId, input)).id;
        await testDockerDatabase(containerId, input);
      } else {
        const input = {
          name: name.trim(),
          type: engine,
          connection_url: isSQLite ? url.trim() : url,
        };
        if (save) return (await saveConnection(input)).id;
        await testConnection(input);
      }
    },
    onSuccess: (id) => {
      if (!id) {
        setTested(true);
        return;
      }
      void queryClient.invalidateQueries({ queryKey: ["connections"] });
      void queryClient.invalidateQueries({ queryKey: ["docker-databases"] });
      onSuccess(id);
    },
    onError: (err) => {
      setTested(false);
      setError(connectionError(err));
    },
  });

  function changed() {
    setTested(false);
    setError("");
  }

  function run(save: boolean) {
    if (!ready || action.isPending || (save && !tested)) return;
    changed();
    action.mutate(save);
  }

  return (
    <div className="space-y-5 pb-8">
      <fieldset disabled={action.isPending}>
        <legend className="mb-3 text-[13px] font-medium">
          Database engine
        </legend>
        <div className="grid grid-cols-2 gap-2 sm:grid-cols-5">
          {Object.entries(engines).map(([value, label]) => (
            <label key={value} className="relative cursor-pointer">
              <input
                type="radio"
                name="database-engine"
                value={value}
                checked={engine === value}
                className="peer sr-only"
                onChange={() => {
                  changed();
                  setEngine(value as DatabaseType);
                  setUrl("");
                  setContainerId("");
                  setDatabase("");
                }}
              />
              <span className="flex h-full min-h-[100px] flex-col items-center justify-center gap-2.5 rounded-xl border border-border bg-card p-3 text-center text-[11px] font-medium text-muted-foreground transition-colors hover:bg-muted/40 peer-checked:border-primary/40 peer-checked:bg-primary/5 peer-checked:text-foreground peer-focus-visible:outline peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-ring peer-disabled:cursor-not-allowed peer-disabled:opacity-50">
                <DatabaseMark type={value} small />
                {label}
              </span>
              {engine === value && (
                <Check
                  className="pointer-events-none absolute end-2 top-2 h-3 w-3 text-primary"
                  aria-hidden="true"
                />
              )}
            </label>
          ))}
        </div>
      </fieldset>
      {engine !== "d1" && !isSQLite && (
        <fieldset disabled={action.isPending}>
          <SegmentedControl
            label="Connection method"
            value={method}
            options={[
              { value: "url", label: "Connection URL", icon: Link2 },
              { value: "docker", label: "Docker", icon: Container },
              { value: "manual", label: "Details", icon: SlidersHorizontal },
            ]}
            onChange={(value) => {
              changed();
              setMethod(value);
            }}
          />
        </fieldset>
      )}
      {engine === "d1" || (!isSQLite && method === "manual") ? (
        <ConnectionForm
          key={engine}
          initialType={engine}
          onSuccess={onSuccess}
          onCancel={onCancel}
        />
      ) : (
        <form
          className="space-y-5"
          onSubmit={(event) => {
            event.preventDefault();
            run(tested);
          }}
        >
          <Surface className="p-5 sm:p-6">
            <fieldset disabled={action.isPending} className="min-w-0 space-y-5">
              {isDocker && (
                <FormField id="add-container" label="Docker container">
                  <div className="flex gap-2">
                    <Select
                      id="add-container"
                      aria-label="Docker container"
                      className="min-w-0 flex-1"
                      placeholder={
                        discovery.isFetching
                          ? "Scanning…"
                          : "Select a container"
                      }
                      items={Object.fromEntries(
                        containers.map((item) => [item.id, item.name]),
                      )}
                      value={container?.id ?? null}
                      disabled={!containers.length || action.isPending}
                      onValueChange={(id) => {
                        const selected = containers.find(
                          (item) => item.id === id,
                        );
                        if (!selected) return;
                        changed();
                        setContainerId(selected.id);
                        setName(selected.name);
                        setDatabase(selected.database);
                      }}
                    >
                      {containers.map((item) => (
                        <Select.Option key={item.id} value={item.id}>
                          {item.name}
                        </Select.Option>
                      ))}
                    </Select>
                    <Button
                      type="button"
                      variant="secondary"
                      disabled={discovery.isFetching}
                      loading={discovery.isFetching}
                      onClick={() => void discovery.refetch()}
                    >
                      Scan again
                    </Button>
                  </div>
                  {!discovery.isFetching && !containers.length && (
                    <p role="status" className="text-sm text-muted-foreground">
                      {discovery.isError || discovery.data?.hint ? (
                        <>
                          Docker discovery unavailable.{" "}
                          <a
                            href="https://velld.vercel.app/docs/troubleshooting#docker-discovery-is-unavailable"
                            target="_blank"
                            rel="noreferrer"
                            className="underline"
                          >
                            Docker setup help
                            <span className="sr-only">
                              {" "}
                              (opens in a new tab)
                            </span>
                          </a>
                        </>
                      ) : (
                        "No matching containers."
                      )}
                    </p>
                  )}
                </FormField>
              )}
              <ConnectionInput
                id="add-name"
                label="Name"
                required
                autoComplete="off"
                value={name}
                onChange={(event) => {
                  changed();
                  setName(event.target.value);
                }}
              />
              {usesPathOrUrl ? (
                <ConnectionInput
                  id={isSQLite ? "add-sqlite-path" : "add-url"}
                  label={isSQLite ? "File path" : "Connection URL"}
                  type={isSQLite ? undefined : "password"}
                  required
                  autoComplete="off"
                  spellCheck={false}
                  placeholder={
                    isSQLite ? "/path/to/database.db" : placeholders[engine]
                  }
                  value={url}
                  onChange={(event) => {
                    changed();
                    setUrl(event.target.value);
                  }}
                />
              ) : (
                container && (
                  <ConnectionInput
                    id="add-database"
                    label="Database"
                    value={database}
                    required
                    onChange={(event) => {
                      changed();
                      setDatabase(event.target.value);
                    }}
                  />
                )
              )}
            </fieldset>
          </Surface>
          {error && (
            <p role="alert" className="text-sm text-destructive">
              {error}
            </p>
          )}
          {tested && (
            <p role="status" className="text-sm text-foreground">
              Connection successful
            </p>
          )}
          <div className="flex flex-wrap justify-end gap-3">
            <Button
              type="button"
              variant="secondary"
              disabled={action.isPending}
              onClick={onCancel}
            >
              Cancel
            </Button>
            <Button
              type="button"
              variant="secondary"
              disabled={!ready || action.isPending}
              loading={action.isPending && !action.variables}
              onClick={() => run(false)}
            >
              {action.isPending && !action.variables
                ? "Testing…"
                : "Test connection"}
            </Button>
            <Button
              type="submit"
              variant="primary"
              disabled={!ready || !tested || action.isPending}
              loading={action.isPending && !!action.variables}
            >
              {action.isPending && action.variables
                ? "Saving…"
                : "Save connection"}
            </Button>
          </div>
        </form>
      )}
    </div>
  );
}
