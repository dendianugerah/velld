import { expect, test } from "bun:test";
import { backupDatabaseName } from "./backup-display";

test.each([
  ["/data/inventory.db", "inventory.db"],
  [String.raw`C:\data\Inventory Local.db`, "Inventory Local.db"],
  ["inventory.db", "inventory.db"],
  ["", ""],
])("uses the SQLite filename for %s", (path, name) => {
  expect(backupDatabaseName({ database_type: "sqlite", database_name: path })).toBe(name);
});

test.each([
  ["postgresql", "tenant/eu"],
  ["d1", "d1-database-id"],
])("preserves %s database names", (type, name) => {
  expect(backupDatabaseName({ database_type: type, database_name: name })).toBe(name);
});
