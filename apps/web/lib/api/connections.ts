import { Connection, ConnectionForm } from "@/types/connection";
import { ApiError, apiRequest, isRecord } from "@/lib/api-client";
import { typeLabels } from "@/types/base";

export interface DockerDatabase {
  id: string;
  name: string;
  type: Connection['type'];
  host: string;
  port: number;
  database: string;
}

export function discoverDockerDatabases() {
  return apiRequest<{ containers: DockerDatabase[]; hint?: string }>('/api/connections/docker');
}

type DockerConnectionInput = { database: string; name: string };

export function importDockerDatabase(id: string, input: DockerConnectionInput) {
  return apiRequest<{ id: string }>(`/api/connections/docker/${encodeURIComponent(id)}`, {
    method: 'POST',
    body: JSON.stringify(input),
  });
}

export function testDockerDatabase(id: string, input: DockerConnectionInput) {
  return apiRequest(`/api/connections/docker/${encodeURIComponent(id)}/test`, {
    method: 'POST',
    body: JSON.stringify(input),
  });
}

export async function getConnections(): Promise<Connection[]> {
  return apiRequest<Connection[]>("/api/connections");
}

export async function getConnection(id: string): Promise<Connection> {
  let value: unknown;
  try {
    value = await apiRequest<unknown>(`/api/connections/${encodeURIComponent(id)}`);
  } catch (error) {
    if (error instanceof ApiError && error.status === 500 &&
        error.message === "sql: no rows in result set") {
      throw new ApiError(404, "Connection not found.");
    }
    throw error;
  }
  if (!isRecord(value) || value.id !== id ||
      typeof value.type !== "string" || !Object.hasOwn(typeLabels, value.type) ||
      !["name", "host", "username", "password", "database_name", "status"].every(key => typeof value[key] === "string") ||
      !["port", "database_size"].every(key => typeof value[key] === "number" && Number.isFinite(value[key])) ||
      !["ssl", "ssh_enabled", "s3_cleanup_on_retention"].every(key => typeof value[key] === "boolean") ||
      !["d1_account_id", "d1_database_id", "mongo_auth_source", "ssh_host", "ssh_username", "ssh_password", "ssh_private_key"].every(key => value[key] === undefined || typeof value[key] === "string") ||
      (value.ssh_port !== undefined && typeof value.ssh_port !== "number") ||
      (value.selected_databases != null &&
        (!Array.isArray(value.selected_databases) || !value.selected_databases.every(name => typeof name === "string")))) {
    throw new Error("The API returned invalid connection details.");
  }
  const connection = value as unknown as Connection;
  return { ...connection, database: connection.database_name, selected_databases: connection.selected_databases ?? undefined };
}

type ConnectionInput = ConnectionForm | { name: string; type: Connection['type']; connection_url: string };

export async function testConnection(connection: ConnectionInput) {
  const result = await apiRequest<{ isConnected: boolean; error?: string }>("/api/connections/test", {
    method: "POST",
    body: JSON.stringify(connection),
  });
  if (!result.isConnected) throw new Error(result.error || "Couldn’t connect.");
  return result;
}

export async function saveConnection(connection: ConnectionInput) {
  return apiRequest<Connection>("/api/connections", {
    method: "POST",
    body: JSON.stringify(connection),
  });
}

export async function updateConnection(connection: ConnectionForm & { id: string }) {
  return apiRequest<Connection>("/api/connections", {
    method: "PUT",
    body: JSON.stringify(connection),
  });
}

export async function deleteConnection(params: { id: string; cleanupS3?: boolean }) {
  const url = `/api/connections/${params.id}${params.cleanupS3 ? '?cleanup_s3=true' : ''}`;
  return apiRequest(url, {
    method: "DELETE",
  });
}

export async function discoverDatabases(id: string): Promise<{ databases: string[] }> {
  return apiRequest<{ databases: string[] }>(`/api/connections/${id}/discover`);
}

export async function updateSelectedDatabases(id: string, databases: string[]) {
  return apiRequest(`/api/connections/${id}/databases`, {
    method: "PUT",
    body: JSON.stringify({ databases }),
  });
}

export async function updateConnectionSettings(id: string, settings: { s3_cleanup_on_retention?: boolean }) {
  return apiRequest(`/api/connections/${id}/settings`, {
    method: "POST",
    body: JSON.stringify(settings),
  });
}

export interface UpgradeInfo {
  supported: boolean;
  container_id?: string;
  container_name?: string;
  current_image?: string;
  database_type: string;
  hint?: string;
}

export interface UpgradeResult {
  status: "upgraded" | "rolled_back";
  container_id: string;
  container_name: string;
  previous_image: string;
  target_image: string;
  previous_version?: string;
  current_version?: string;
  snapshot_backup_id: string;
  health_check?: string;
  rolled_back: boolean;
  rollback_verified?: boolean;
  error?: string;
}

export async function getConnectionUpgradeInfo(id: string, signal?: AbortSignal): Promise<UpgradeInfo> {
  const { data } = await apiRequest<{ data: UpgradeInfo }>(`/api/connections/${encodeURIComponent(id)}/upgrade`, {
    signal,
  });
  return data;
}

export async function upgradeConnectionContainer(id: string, targetImage: string, signal?: AbortSignal): Promise<UpgradeResult> {
  const { data } = await apiRequest<{ data: UpgradeResult }>(`/api/connections/${encodeURIComponent(id)}/upgrade`, {
    method: "POST",
    body: JSON.stringify({ target_image: targetImage }),
    signal,
  });
  return data;
}