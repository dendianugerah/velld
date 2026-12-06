import { expect, test } from "bun:test";
import { backupActions } from "./backup-actions";

test.each([
  ["postgresql", true, ["pg18", "compare", "branch"]],
  ["mysql", true, ["compare", "branch"]],
  ["mariadb", true, ["branch"]],
  ["mongodb", true, ["branch"]],
  ["sqlite", true, []],
  ["d1", false, []],
  ["redis", false, []],
])("offers supported actions for completed %s backups", (engine, canRestore, more) => {
  const actions = backupActions(engine, "completed");
  expect(actions.canRestore).toBe(canRestore);
  expect(actions.more.map(action => action.id)).toEqual(more);
});

test.each(["pending", "running", "failed"])("hides recovery actions for %s backups", status => {
  expect(backupActions("postgresql", status)).toEqual({canRestore: false, more: []});
});

test("uses plain-language labels for advanced backup actions", () => {
  expect(backupActions("postgresql", "completed").more.map(action => action.label)).toEqual([
    "Check an upgrade",
    "Compare with another backup",
    "Open a test database",
  ]);
});
