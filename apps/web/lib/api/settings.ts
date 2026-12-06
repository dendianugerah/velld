import { apiRequest } from "@/lib/api-client";
import {
  UpdateSettingsRequest,
  GetSettingsResponse,
  UpdateSettingsResponse,
} from "@/types/settings";

export async function getUserSettings(): Promise<GetSettingsResponse> {
  return apiRequest<GetSettingsResponse>("/api/settings");
}

export async function updateUserSettings(
  settings: UpdateSettingsRequest,
): Promise<UpdateSettingsResponse> {
  // Do not activate a broken destination and make otherwise-local backups fail.
  if (settings.s3_enabled) await testStorageConnection(settings);
  return apiRequest<UpdateSettingsResponse>("/api/settings", {
    method: "PUT",
    body: JSON.stringify(settings),
  });
}

export async function testStorageConnection(
  settings: UpdateSettingsRequest,
): Promise<void> {
  await apiRequest("/api/settings/storage/test", {
    method: "POST",
    body: JSON.stringify(settings),
  });
}
