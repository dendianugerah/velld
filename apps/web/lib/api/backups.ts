import { BackupList, BackupListResponse } from '@/types/backup';
import { isValid, parseISO } from 'date-fns';
import { apiRequest, isRecord } from '../api-client';

function isBackupRow(value: unknown): value is BackupList {
  return isRecord(value) &&
    typeof value.id === 'string' && value.id.trim() !== '' &&
    ['connection_id', 'database_type', 'database_name', 'status', 'path', 'started_time', 'completed_time', 'updated_at']
      .every(key => typeof value[key] === 'string') &&
    (value.connection_name === undefined || typeof value.connection_name === 'string') &&
    ['schedule_id', 's3_object_key', 'verification_message', 'verified_at']
      .every(key => value[key] == null || typeof value[key] === 'string') &&
    (value.verification_status == null || ['pending', 'passed', 'failed', 'skipped'].some(status => status === value.verification_status)) &&
    typeof value.size === 'number' && Number.isFinite(value.size) && value.size >= 0 &&
    typeof value.created_at === 'string' && isValid(parseISO(value.created_at));
}

function isPagination(value: unknown): value is NonNullable<BackupListResponse['pagination']> {
  return isRecord(value) && Object.entries({ total: 0, page: 1, limit: 1, total_pages: 0 })
    .every(([key, minimum]) => {
      const number = value[key];
      return typeof number === 'number' && Number.isSafeInteger(number) && number >= minimum;
    });
}

export interface GetBackupsParams {
  page?: number;
  limit?: number;
  search?: string;
  date?: string;
  status?: string;
  engine?: string;
  verification?: string;
  connection_id?: string;
}

export interface RestoreBackupParams {
  backup_id: string;
  connection_id: string;
}

export async function saveBackup(connectionId: string): Promise<void> {
  return apiRequest('/api/backups', {
    method: 'POST',
    body: JSON.stringify({ connection_id: connectionId }),
  });
}

export async function getBackups(params?: GetBackupsParams): Promise<BackupListResponse> {
  const query = new URLSearchParams();
  if (params?.page) query.set("page", String(params.page));
  if (params?.limit) query.set("limit", String(params.limit));
  if (params?.search) query.set("search", params.search);
  for (const key of ['date', 'status', 'engine', 'verification', 'connection_id'] as const) {
    if (params?.[key] && params[key] !== 'all') query.set(key, params[key]);
  }
  const url = `/api/backups${query.size ? `?${query}` : ""}`;

  const response = await apiRequest<unknown>(url, {
    method: 'GET',
  });
  if (!isRecord(response) || !Array.isArray(response.data) ||
      typeof response.message !== 'string' || !isPagination(response.pagination)) {
    throw new Error('The API returned an invalid backup list.');
  }
  const data = response.data.filter(isBackupRow);
  return { data, message: response.message, pagination: response.pagination, invalidRows: response.data.length - data.length };
}

export async function getBackup(id: string): Promise<BackupList> {
  const result = await apiRequest<unknown>(`/api/backups/${encodeURIComponent(id)}`);
  if (!isRecord(result) || !isBackupRow(result.data) || result.data.id !== id) {
    throw new Error('The API returned invalid backup details.');
  }
  return result.data;
}

export async function downloadBackup(backupId: string): Promise<Blob> {
  return apiRequest<Blob>(`/api/backups/${backupId}/download`, {
    method: 'GET',
    responseType: 'blob',
  });
}

export interface ScheduleBackupParams {
  connection_id: string;
  cron_schedule: string;
  retention_days: number;
}

export type UpdateScheduleParams = Omit<ScheduleBackupParams, 'connection_id'>;

export async function scheduleBackup(params: ScheduleBackupParams): Promise<void> {
  return apiRequest('/api/backups/schedule', {
    method: 'POST',
    body: JSON.stringify(params),
  });
}

export async function updateSchedule(connectionId: string, params: UpdateScheduleParams): Promise<void> {
  return apiRequest(`/api/backups/${connectionId}/schedule`, {
    method: 'PUT',
    body: JSON.stringify(params),
  });
}

export async function disableBackupSchedule(connectionId: string): Promise<void> {
  return apiRequest(`/api/backups/${connectionId}/schedule/disable`, {
    method: 'POST',
  });
}

export async function restoreBackup(params: RestoreBackupParams): Promise<void> {
  return apiRequest('/api/backups/restore', {
    method: 'POST',
    body: JSON.stringify(params),
  });
}

export interface BackupBranch {
  id: string;
  container_name: string;
  database_name: string;
  engine: string;
  state: string;
  connection_string: string;
  expires_at: string;
}

export interface TestDatabase {
  id: string;
  source_type: string;
  source_id: string;
  database_name: string;
  engine: string;
  container_name: string;
  state: "provisioning" | "running" | "deleting" | "deleted" | "failed";
  last_error?: string;
  expires_at: string;
  created_at: string;
}

export async function createBackupBranch(backupId: string, signal: AbortSignal): Promise<BackupBranch> {
  const response = await apiRequest<{ data: BackupBranch }>(`/api/backups/${encodeURIComponent(backupId)}/branch`, {
    method: 'POST',
    signal,
  });
  return response.data;
}

export async function listTestDatabases(sourceId?: string, signal?: AbortSignal): Promise<TestDatabase[]> {
  const query = sourceId ? `?source_id=${encodeURIComponent(sourceId)}` : "";
  const response = await apiRequest<{ data: TestDatabase[] }>(`/api/test-databases${query}`, {
    method: 'GET',
    signal,
  });
  return response.data ?? [];
}

export async function deleteTestDatabase(id: string): Promise<TestDatabase> {
  const response = await apiRequest<{ data: TestDatabase }>(`/api/test-databases/${encodeURIComponent(id)}`, {
    method: 'DELETE',
  });
  return response.data;
}

export interface PG18Report {
  target_version: string;
  source_version?: string;
  status: "not_run" | "pending" | "passed" | "failed";
  message?: string;
  duration_ms: number;
  issues: { category: string; severity: "error" | "warning"; message: string }[];
  omitted_issues?: number;
}

export async function getPG18Report(backupId: string, method: "GET" | "POST", signal?: AbortSignal): Promise<PG18Report> {
  const response = await apiRequest<{ data: PG18Report }>(
    `/api/backups/${encodeURIComponent(backupId)}/pg18-rehearsal`, { method, signal },
  );
  return response.data;
}

export async function compareBackupSchema(
  backupId: string,
  target: { target_backup_id: string } | { target_live: true },
  signal: AbortSignal,
): Promise<string> {
  const response = await apiRequest<{ data: { migration_sql: string } }>(`/api/backups/${encodeURIComponent(backupId)}/schema-diff`, {
    method: 'POST',
    body: JSON.stringify(target),
    signal,
  });
  return response.data.migration_sql;
}

export async function deleteBackup(backupId: string): Promise<void> {
  return apiRequest(`/api/backups/${backupId}`, {
    method: 'DELETE',
  });
}