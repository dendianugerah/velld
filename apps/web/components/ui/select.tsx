"use client";

import { Select as KumoSelect } from "@cloudflare/kumo/components/select";
import type { ComponentProps } from "react";
import { cn } from "@/lib/utils";

function SharedSelect<T, Multiple extends boolean | undefined = false>({
  className,
  size = "base",
  ...props
}: ComponentProps<typeof KumoSelect<T, Multiple>>) {
  return (
    <KumoSelect<T, Multiple>
      {...props}
      size={size}
      className={cn(
        "min-w-0 bg-card ring-input focus-visible:ring-2 focus-visible:ring-ring/25 disabled:cursor-not-allowed disabled:bg-muted disabled:opacity-50",
        size === "base" && "h-10 rounded-lg text-[16px] md:text-[14px]",
        className,
      )}
    />
  );
}

export const Select = Object.assign(SharedSelect, {
  Option: KumoSelect.Option,
  Group: KumoSelect.Group,
  GroupLabel: KumoSelect.GroupLabel,
  Separator: KumoSelect.Separator,
});
