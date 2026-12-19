import type { Backup } from "@/types/backup";

export function backupDatabaseName(backup: Pick<Backup, "database_name" | "database_type">) {
  return backup.database_type === "sqlite"
    ? (backup.database_name.split(/[\\/]/).pop() ?? "")
    : backup.database_name;
}
