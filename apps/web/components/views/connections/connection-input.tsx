import type { ComponentProps } from "react";
import { FormField, FormInput } from "@/components/ui/form-field";

export function ConnectionInput({
  id,
  label,
  ...props
}: Omit<ComponentProps<typeof FormInput>, "aria-label"> & {
  id: string;
  label: string;
}) {
  return (
    <FormField id={id} label={label}>
      <FormInput id={id} aria-label={label} {...props} />
    </FormField>
  );
}
