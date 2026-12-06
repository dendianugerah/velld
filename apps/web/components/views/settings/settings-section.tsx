import type { ReactNode } from "react";
import { LayerCard } from "@cloudflare/kumo/components/layer-card";
import type { InputProps } from "@cloudflare/kumo/components/input";
import { FormField, FormInput } from "@/components/ui/form-field";
import { Label } from "@/components/ui/label";
import { Skeleton } from "@/components/ui/skeleton";
import { Switch } from "@/components/ui/switch";
import { cn } from "@/lib/utils";
import { Button } from "@/components/ui/button";

export function SettingsSection({
  id,
  title,
  description,
  isLoading,
  error,
  onRetry,
  children,
}: {
  id: string;
  title: string;
  description?: string;
  isLoading?: boolean;
  error?: unknown;
  onRetry?: () => void;
  children: ReactNode;
}) {
  return (
    <section id={id} className="scroll-mt-20" aria-labelledby={`${id}-heading`}>
      <h2
        id={`${id}-heading`}
        className="text-[18px] font-semibold tracking-[-0.035em]"
      >
        {title}
      </h2>
      {description && (
        <p className="mt-1.5 text-[13px] leading-relaxed text-muted-foreground">
          {description}
        </p>
      )}
      {error ? (
        <div
          role="alert"
          className="mt-4 space-y-3 rounded-xl border p-5 text-sm"
        >
          <p>Couldn’t load {title.toLowerCase()} settings.</p>
          {onRetry && (
            <Button variant="outline" size="sm" onClick={onRetry}>
              Try again
            </Button>
          )}
        </div>
      ) : isLoading ? (
        <SettingsCard>
          {[0, 1, 2].map((i) => (
            <Skeleton key={i} className="h-10" />
          ))}
        </SettingsCard>
      ) : (
        children
      )}
    </section>
  );
}

export function SettingsCard({
  className,
  children,
}: {
  className?: string;
  children: ReactNode;
}) {
  return (
    <LayerCard className="form-surface mt-5 shadow-none">
      <div className={cn("space-y-6 p-5 sm:p-6", className)}>{children}</div>
    </LayerCard>
  );
}

export function SettingsSwitch({
  id,
  label,
  description,
  icon,
  className,
  ...props
}: React.ComponentProps<typeof Switch> & {
  id: string;
  label: string;
  description?: string;
  icon?: ReactNode;
}) {
  return (
    <div className={cn("flex items-center justify-between gap-4", className)}>
      <div className="flex items-center gap-3">
        {icon && (
          <div className="rounded-md bg-muted p-2 text-muted-foreground [&_svg]:h-4 [&_svg]:w-4">
            {icon}
          </div>
        )}
        <div className="space-y-1">
          <Label htmlFor={id} className="text-[13px] font-medium">
            {label}
          </Label>
          {description && (
            <p className="text-xs leading-relaxed text-muted-foreground">
              {description}
            </p>
          )}
        </div>
      </div>
      <Switch id={id} aria-label={label} {...props} />
    </div>
  );
}

export function SettingsInput({
  id,
  label,
  hint,
  env,
  ...props
}: InputProps & { id: string; label: string; hint?: string; env?: boolean }) {
  return (
    <FormField
      id={id}
      hint={hint}
      label={
        <>
          {label}
          {env && (
            <span className="ml-2 text-xs text-muted-foreground">
              (env var)
            </span>
          )}
        </>
      }
    >
      <FormInput
        id={id}
        aria-label={label}
        aria-describedby={hint ? `${id}-hint` : undefined}
        disabled={env}
        className={env ? "bg-muted cursor-not-allowed" : undefined}
        {...props}
      />
    </FormField>
  );
}
