import { describe, expect, test } from "bun:test";
import { connectionFormValues, connectionPayload, d1ConnectionPayload, parseConnectionUrl, sqliteConnectionPayload } from "./connection-form";

describe("connection URL submission", () => {
  test("returns decoded PostgreSQL credentials and TLS preference for the current submission", () => {
    expect(parseConnectionUrl("postgres://backup%40team:p%3A%40ss@db.internal:5433/app%20data?sslmode=disable")).toEqual({
      type: "postgresql", host: "db.internal", port: 5433, username: "backup@team", password: "p:@ss", database: "app data", mongo_auth_source: "", ssl: false,
    });
  });
  test("preserves MongoDB authentication database and tls=false", () => {
    expect(parseConnectionUrl("mongodb://user:pass@localhost/app?authSource=admin&tls=false")).toMatchObject({ type: "mongodb", port: 27017, mongo_auth_source: "admin", database: "app", ssl: false });
  });
  test("supports IPv6 without URL brackets in the connection host", () => {
    expect(parseConnectionUrl("mysql://user:pass@[::1]:3307/app")).toMatchObject({ host: "::1", port: 3307, ssl: true });
  });
  test("rejects unsupported and malformed URLs without repeating their credentials", () => {
    for (const value of ["https://user:private@host/db", "postgres://", "postgres://user:%ZZ@host/db", "mysql://user:private@host:99999/db"]) {
      expect(() => parseConnectionUrl(value)).toThrow();
      try { parseConnectionUrl(value); } catch (error) { expect(error.message).not.toContain("private"); }
    }
  });
});

test("D1 submissions exclude SQL credentials, and editing does not require the stored token", () => {
  const values = connectionFormValues({ type: "d1", name: " D1 backup ", host: "api.cloudflare.com", d1_account_id: " account ", d1_database_id: " database " });
  const payload = d1ConnectionPayload({ ...values, password: "sql-only", ssh_enabled: true, ssh_private_key: "ssh-only" });
  expect(payload).toMatchObject({ name: "D1 backup", type: "d1", d1_account_id: "account", d1_database_id: "database", password: "" });
  expect(payload.ssh_private_key).toBeUndefined();
  expect(payload.d1_api_token).toBeUndefined();
  expect(d1ConnectionPayload({ ...values, d1_api_token: " new-token " }).d1_api_token).toBe("new-token");
});

test("SQLite submissions send only the file path without network or SSH fields", () => {
  const values = connectionFormValues({ type: "sqlite", name: " Local app ", host: "/data/app.db", database_name: " /data/app.db " });
  const payload = sqliteConnectionPayload({ ...values, username: "root", password: "secret", ssh_enabled: true });
  expect(payload).toEqual({
    name: "Local app", type: "sqlite", host: "/data/app.db", port: 0, username: "", password: "", database: "/data/app.db", ssl: false, ssh_enabled: false,
  });
});

test("editor URL submissions replace database fields but keep the SSH tunnel", () => {
  const values = {
    ...connectionFormValues(),
    name: " Imported database ",
    d1_api_token: "unused",
    ssh_enabled: true,
    ssh_host: "jump.internal",
    ssh_username: "backup",
    ssh_private_key: "test key",
  };
  const payload = connectionPayload(values, "key", "mysql://user:pass@db/app");
  expect(payload).toMatchObject({
    type: "mysql", name: "Imported database", host: "db", port: 3306,
    database: "app", ssh_host: "jump.internal", ssh_port: 22, ssh_private_key: "test key",
  });
  expect(payload).not.toHaveProperty("d1_api_token");
  expect(values.name).toBe(" Imported database ");
  expect(() => connectionPayload(values, "password", "mysql://user:pass@db/app"))
    .toThrow("Complete the SSH host, port, username, and authentication details.");
  expect(() => connectionPayload(values, "key", ""))
    .toThrow("Enter a URL like postgres://");
});

test("manual editor submissions keep engine-specific validation", () => {
  const values = connectionFormValues();
  expect(() => connectionPayload({ ...values, type: "d1" }, "password"))
    .toThrow("Enter a connection name.");
  expect(() => connectionPayload({ ...values, type: "sqlite", name: "Local" }, "password"))
    .toThrow("Enter a connection name and file path.");
  expect(() => connectionPayload({ ...values, name: "Backend", host: "db", port: NaN }, "password"))
    .toThrow("Enter a name, host, and a port between 1 and 65535.");
});
