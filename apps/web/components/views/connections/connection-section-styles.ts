import { cn } from "@/lib/utils";

export const connectionSectionsClass =
  "flex w-fit max-w-full flex-wrap gap-1 rounded-xl border border-border bg-muted/60 p-1";

export function connectionSectionClass(active: boolean) {
  return cn(
    "cursor-pointer rounded-lg border border-transparent px-3.5 py-2 text-xs font-medium transition-colors focus-visible:outline focus-visible:outline-2 focus-visible:outline-ring",
    active
      ? "border-border bg-card text-foreground shadow-xs"
      : "text-muted-foreground hover:text-foreground",
  );
}
