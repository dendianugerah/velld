let API_BASE: string | null = null;

async function getConfig() {
  if (API_BASE === null) {
    const response = await fetch('/api/config');
    if (!response.ok) throw new Error('Could not load the Velld API configuration.');
    const config: unknown = await response.json().catch(() => null);
    const apiUrl = isRecord(config) ? config.apiUrl : undefined;
    try {
      if (typeof apiUrl !== 'string') throw new TypeError();
      const url = new URL(apiUrl);
      if (!['http:', 'https:'].includes(url.protocol) ||
          url.username || url.password || url.search || url.hash) throw new TypeError();
      API_BASE = url.href.replace(/\/+$/, '');
    } catch {
      throw new Error('Set NEXT_PUBLIC_API_URL to a valid HTTP or HTTPS API URL.');
    }
  }
  return API_BASE;
}

export function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null && !Array.isArray(value);
}

export class ApiError extends Error {
  constructor(public status: number, message: string) {
    super(message);
    this.name = 'ApiError';
  }
}

interface ExtendedRequestInit extends RequestInit {
  responseType?: 'json' | 'blob';
  auth?: 'public' | 'session';
}

async function errorMessage(response: Response) {
  const fallback = `API request failed (HTTP ${response.status}).`;
  const body = await response.text().catch(() => '');
  try {
    const json: unknown = JSON.parse(body);
    const values = isRecord(json) ? [json.error, json.message] : [json];
    for (const value of values) {
      if (typeof value === 'string' && value.trim()) return value.trim();
    }
    return fallback;
  } catch {
    const contentType = response.headers.get('content-type')?.toLowerCase();
    return (!contentType || contentType.startsWith('text/plain')) && body.trim() && !body.trimStart().startsWith('<')
      ? body.trim()
      : fallback;
  }
}

export async function apiRequest<T>(
  endpoint: string,
  { auth = 'session', responseType, ...options }: ExtendedRequestInit = {}
): Promise<T> {
  const apiUrl = await getConfig();
  const token = auth === 'session' ? localStorage.getItem('token') : null;
  const headers = {
    'Content-Type': 'application/json',
    ...(token && { Authorization: `Bearer ${token}` }),
    ...options.headers,
  };

  const response = await fetch(`${apiUrl}${endpoint}`, {
    ...options,
    headers,
  });

  if (!response.ok) {
    if (response.status === 401 && token && localStorage.getItem('token') === token) {
      localStorage.removeItem('token');
      window.location.href = '/login';
    }
    throw new ApiError(response.status, await errorMessage(response));
  }

  if (response.status === 204) {
    return undefined as T;
  }

  if (responseType === 'blob') {
    return response.blob() as T;
  }

  return response.json().catch(() => {
    throw new Error('The API returned an invalid JSON response.');
  });
}
