const restoreEngines = ["postgresql", "mysql", "mariadb", "mongodb", "sqlite"];
const moreActions = [
  {id: "pg18", label: "Test on PG 18", engines: ["postgresql"]},
  {id: "compare", label: "Compare schema", engines: ["postgresql", "mysql"]},
  {id: "branch", label: "Make a test copy", engines: ["postgresql", "mysql", "mariadb", "mongodb"]},
];

export function backupActions(engine: string, status: string) {
  const complete = status === "completed";
  return {
    canRestore: complete && restoreEngines.includes(engine),
    more: complete ? moreActions.filter(action => action.engines.includes(engine)) : [],
  };
}
