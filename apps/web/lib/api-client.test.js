import { afterEach, beforeEach, expect, mock, test } from "bun:test";
import { apiRequest } from "./api-client";
import { login } from "./api/auth";
import { getBackups } from "./api/backups";
import { getConnection } from "./api/connections";
import { updateUserSettings } from "./api/settings";

const credentials = { username: "user", password: "wrong" };
const originalGlobals = Object.fromEntries(
  ["fetch", "localStorage", "window"].map((key) => [
    key,
    Object.getOwnPropertyDescriptor(globalThis, key),
  ]),
);

let fetchMock;
let storage;
let location;
let config;
let response;

beforeEach(() => {
  storage = new Map([["token", "active-session"]]);
  location = { href: "/connections" };
  config = { apiUrl: "https://api.example.test/" };
  fetchMock = mock(async (url) =>
    url === "/api/config" ? Response.json(config) : response,
  );
  for (const [key, value] of Object.entries({
    fetch: fetchMock,
    window: { location },
    localStorage: {
      getItem: (key) => storage.get(key) ?? null,
      setItem: (key, value) => storage.set(key, value),
      removeItem: (key) => storage.delete(key),
    },
  })) {
    Object.defineProperty(globalThis, key, { value, configurable: true });
  }
});

afterEach(() => {
  for (const [key, descriptor] of Object.entries(originalGlobals)) {
    if (descriptor) Object.defineProperty(globalThis, key, descriptor);
    else delete globalThis[key];
  }
});

test("rejects invalid API configuration before sending any request to the API", async () => {
  for (const apiUrl of [
    undefined,
    "javascript:alert(1)",
    "/api",
    "https://user:pass@api.example.test/",
  ]) {
    config = { apiUrl };
    await expect(apiRequest("/api/connections")).rejects.toThrow(
      "Set VELLD_API_URL",
    );
  }
  expect(fetchMock.mock.calls.map(([url]) => url)).toEqual(
    Array(4).fill("/api/config"),
  );
});

test("an invalid object-storage destination is never persisted as enabled", async () => {
  fetchMock.mockImplementation(async (url) =>
    url === "/api/config"
      ? Response.json(config)
      : Response.json(
          { message: "invalid storage settings: enter an S3 endpoint" },
          { status: 400 },
        ),
  );
  await expect(updateUserSettings({ s3_enabled: true })).rejects.toThrow(
    "enter an S3 endpoint",
  );
  expect(
    fetchMock.mock.calls.filter(([, options]) => options?.method === "PUT"),
  ).toHaveLength(0);
});

test("storage must pass its connection test before its settings are saved", async () => {
  fetchMock.mockImplementation(async (url) =>
    url === "/api/config" ? Response.json(config) : Response.json({ data: {} }),
  );
  await updateUserSettings({ s3_enabled: true, s3_bucket: "test-backups" });
  expect(
    fetchMock.mock.calls
      .filter(([, options]) => options?.method)
      .map(([url, options]) => [new URL(url).pathname, options.method]),
  ).toEqual([
    ["/api/settings/storage/test", "POST"],
    ["/api/settings", "PUT"],
  ]);
});

test("disabling storage and changing notifications do not require a storage connection", async () => {
  fetchMock.mockImplementation(async (url) =>
    url === "/api/config" ? Response.json(config) : Response.json({ data: {} }),
  );
  await updateUserSettings({ s3_enabled: false });
  await updateUserSettings({ notify_webhook: false });
  expect(
    fetchMock.mock.calls
      .filter(([, options]) => options?.method)
      .map(([, options]) => options.method),
  ).toEqual(["PUT", "PUT"]);
});

test("invalid credentials leave the active session unchanged; a protected 401 expires it", async () => {
  response = Response.json({ message: "Invalid credentials" }, { status: 401 });
  await expect(login(credentials)).rejects.toMatchObject({
    status: 401,
    message: "Invalid credentials",
  });
  expect(fetchMock.mock.calls.at(-1)[1].headers.Authorization).toBeUndefined();
  expect(storage.get("token")).toBe("active-session");
  expect(location.href).toBe("/connections");

  response = new Response("Unauthorized\n", { status: 401 });
  await expect(apiRequest("/api/connections")).rejects.toMatchObject({
    status: 401,
    message: "Unauthorized",
  });
  expect(fetchMock.mock.calls.at(-1)[1].headers.Authorization).toBe(
    "Bearer active-session",
  );
  expect(storage.has("token")).toBe(false);
  expect(location.href).toBe("/login");
});

test("does not persist an invalid sign-in response", async () => {
  response = Response.json({ data: { token: 42 } });
  await expect(login(credentials)).rejects.toThrow(
    "did not return a valid sign-in token",
  );
  expect(storage.get("token")).toBe("active-session");
});

test("normalizes JSON, plain-text and HTML error responses", async () => {
  for (const [body, contentType, message] of [
    [
      '{"error":" Failed to connect "}',
      "application/json",
      "Failed to connect",
    ],
    [" Failed to connect\n", "text/plain", "Failed to connect"],
    ["<html>Proxy error</html>", "text/html", "API request failed (HTTP 500)."],
    ['{"message":42}', "application/json", "API request failed (HTTP 500)."],
  ]) {
    response = new Response(body, {
      status: 500,
      headers: { "Content-Type": contentType },
    });
    await expect(apiRequest("/api/connections")).rejects.toMatchObject({
      status: 500,
      message,
    });
  }
});

test("preserves valid history rows and reports malformed rows", async () => {
  const row = {
    id: "backup-1",
    connection_id: "connection-1",
    database_type: "sqlite",
    database_name: "/data/db.sqlite",
    status: "completed",
    path: "/backups/db.sqlite",
    size: 2048,
    created_at: "2026-01-01T12:00:00Z",
    started_time: "",
    completed_time: "",
    updated_at: "",
    s3_object_key: null,
    schedule_id: null,
  };
  const page = {
    message: "Backups retrieved successfully",
    pagination: { total: 4, page: 1, limit: 10, total_pages: 1 },
    data: [
      row,
      { ...row, created_at: "not a date" },
      { ...row, path: {} },
      null,
    ],
  };
  response = Response.json(page);
  await expect(getBackups()).resolves.toMatchObject({
    data: [row],
    invalidRows: 3,
    pagination: page.pagination,
  });
  response = Response.json({
    ...page,
    pagination: { ...page.pagination, total_pages: "1" },
  });
  await expect(getBackups()).rejects.toThrow("invalid backup list");
});

test("distinguishes the connection API’s missing-row response from other server errors", async () => {
  response = Response.json(
    { message: "sql: no rows in result set" },
    { status: 500 },
  );
  await expect(getConnection("missing")).rejects.toMatchObject({ status: 404 });
  response = Response.json({ message: "Database busy" }, { status: 500 });
  await expect(getConnection("missing")).rejects.toMatchObject({ status: 500 });
  response = Response.json({
    id: "missing",
    selected_databases: "not an array",
  });
  await expect(getConnection("missing")).rejects.toThrow(
    "invalid connection details",
  );
});
