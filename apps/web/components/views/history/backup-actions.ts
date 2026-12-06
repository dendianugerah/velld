const restoreEngines = ["postgresql", "mysql", "mariadb", "mongodb", "sqlite"];
const moreActions = [
  {id: "pg18", label: "Check an upgrade", engines: ["postgresql"]},
  {id: "compare", label: "Compare with another backup", engines: ["postgresql", "mysql"]},
  {id: "branch", label: "Open a test database", engines: ["postgresql", "mysql", "mariadb", "mongodb"]},
];

export function backupActions(engine: string, status: string) {
  const complete = status === "completed";
  return {
    canRestore: complete && restoreEngines.includes(engine),
    more: complete ? moreActions.filter(action => action.engines.includes(engine)) : [],
  };
}
