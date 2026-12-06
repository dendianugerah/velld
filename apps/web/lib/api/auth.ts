import { Auth, Profile } from "@/types/auth";
import { apiRequest, isRecord } from "@/lib/api-client";

export async function login(auth: Auth): Promise<void> {
  const response = await apiRequest<unknown>('/api/auth/login', {
    method: 'POST',
    body: JSON.stringify(auth),
    auth: 'public',
  });
  if (!isRecord(response) || !isRecord(response.data) ||
      typeof response.data.token !== 'string' || !response.data.token.trim()) {
    throw new Error('The API did not return a valid sign-in token.');
  }
  localStorage.setItem('token', response.data.token);
}

export async function getProfile(): Promise<Profile> {
  return apiRequest<Profile>('/api/auth/profile');
}