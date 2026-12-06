import type { Connection, ConnectionForm } from "@/types/connection";
import type { DatabaseType } from "@/types/base";

export const connectionPorts: Record<DatabaseType, number> = { postgresql: 5432, mysql: 3306, mongodb: 27017, sqlite: 0, d1: 443 };

export function connectionFormValues(connection?: Connection): ConnectionForm {
  return {
    name: connection?.name ?? "", type: connection?.type ?? "postgresql", host: connection?.host ?? "",
    port: connection?.port ?? 5432, username: connection?.username ?? "", password: connection?.password ?? "",
    database: connection?.database_name ?? "", mongo_auth_source: connection?.mongo_auth_source ?? "",
    d1_account_id: connection?.d1_account_id ?? "", d1_database_id: connection?.d1_database_id ?? "",
    ssl: connection?.ssl ?? true, ssh_enabled: connection?.ssh_enabled ?? false,
    ssh_host: connection?.ssh_host ?? "", ssh_port: connection?.ssh_port || 22,
    ssh_username: connection?.ssh_username ?? "", ssh_password: connection?.ssh_password ?? "",
    ssh_private_key: connection?.ssh_private_key ?? "",
  };
}

export function sqliteConnectionPayload(values: ConnectionForm): ConnectionForm {
  const path = values.database.trim();
  return {
    name: values.name.trim(), type: "sqlite", host: path, port: 0, username: "", password: "", database: path, ssl: false, ssh_enabled: false,
  };
}

export function d1ConnectionPayload(values: ConnectionForm): ConnectionForm {
  return {
    name: values.name.trim(), type: "d1", host: "", port: connectionPorts.d1, username: "", password: "", database: "", ssl: true, ssh_enabled: false,
    d1_account_id: values.d1_account_id?.trim(), d1_database_id: values.d1_database_id?.trim(),
    d1_api_token: values.d1_api_token?.trim(),
  };
}

// Submit these values directly: parsing must not depend on a React state update.
export function parseConnectionUrl(value: string): Partial<ConnectionForm> {
  let url: URL;
  try { url = new URL(value.trim()); } catch { throw new Error("Enter a URL like postgres://user:password@host:5432/database."); }
  const types: Record<string, DatabaseType> = { "postgres:": "postgresql", "postgresql:": "postgresql", "mysql:": "mysql", "mongodb:": "mongodb", "mongo:": "mongodb" };
  const type = types[url.protocol];
  if (!type) throw new Error("Use a PostgreSQL, MySQL, or MongoDB URL with an individual host and port.");
  if (!url.hostname) throw new Error("Add a database hostname to the URL.");
  const port = url.port ? Number(url.port) : connectionPorts[type];
  if (!Number.isInteger(port) || port < 1 || port > 65535) throw new Error("Use a port between 1 and 65535.");
  try {
    return {
      type, host: url.hostname.replace(/^\[|\]$/g, ""), port,
      username: decodeURIComponent(url.username), password: decodeURIComponent(url.password),
      database: decodeURIComponent(url.pathname.slice(1)), mongo_auth_source: url.searchParams.get("authSource") ?? "",
      ssl: url.searchParams.get("sslmode") !== "disable" && url.searchParams.get("ssl") !== "false" && url.searchParams.get("tls") !== "false",
    };
  } catch { throw new Error("Check the URL’s percent-encoded username, password, and database name."); }
}

export function connectionError(error: unknown): string {
  return error instanceof Error && error.message ? error.message : "Something went wrong. Please try again.";
}

export function connectionPayload(values: ConnectionForm, auth: "password" | "key", url?: string): ConnectionForm {
  const data = { ...values, ...(url !== undefined && parseConnectionUrl(url)) };
  data.name = data.name.trim();
  if (data.type === "d1") {
    if (!data.name) throw new Error("Enter a connection name.");
    return d1ConnectionPayload(data);
  }
  if (data.type === "sqlite") {
    if (!data.name || !data.database.trim()) throw new Error("Enter a connection name and file path.");
    return sqliteConnectionPayload(data);
  }
  delete data.d1_account_id;
  delete data.d1_database_id;
  delete data.d1_api_token;
  data.host = data.host.trim();
  if (!data.name || !data.host || !Number.isInteger(data.port) || data.port < 1 || data.port > 65535) {
    throw new Error("Enter a name, host, and a port between 1 and 65535.");
  }
  if (data.ssh_enabled && (!data.ssh_host?.trim() || !data.ssh_username?.trim() || !data.ssh_port ||
    !(auth === "key" ? data.ssh_private_key?.trim() : data.ssh_password))) {
    throw new Error("Complete the SSH host, port, username, and authentication details.");
  }
  return data;
}
