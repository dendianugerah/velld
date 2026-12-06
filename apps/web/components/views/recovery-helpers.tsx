import {
  useEffect,
  useRef,
  useState,
  type ComponentProps,
  type ReactNode,
  type RefObject,
} from "react";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { FieldHelp } from "@/components/ui/field-help";
import { recoveryError } from "./history/recovery-error";

export function useInitialRecoveryData<T>(
  key: string,
  load: (key: string, signal: AbortSignal) => Promise<T>,
  setError: (message: string) => void,
  fallback: string,
) {
  const [data, setData] = useState<T | null>(null);
  const [loading, setLoading] = useState(true);
  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    load(key, signal)
      .then((result) => {
        if (!signal.aborted) setData(result);
      })
      .catch((err) => {
        if (!signal.aborted) setError(recoveryError(err, fallback));
      })
      .finally(() => {
        if (!signal.aborted) setLoading(false);
      });
    return () => controller.abort();
  }, [key, load, setError, fallback]);
  return { data, setData, loading };
}

export function useRecoveryRequest(scope?: string) {
  const [pending, setPending] = useState(false);
  const [error, setError] = useState("");
  const request = useRef<AbortController | null>(null);
  useEffect(() => () => request.current?.abort(), [scope]);

  async function run<T>(
    fallback: string,
    action: (signal: AbortSignal) => Promise<T>,
    onSuccess: (result: T, signal: AbortSignal) => void | Promise<void>,
  ) {
    const controller = new AbortController();
    const { signal } = controller;
    request.current = controller;
    setError("");
    setPending(true);
    try {
      const result = await action(signal);
      if (!signal.aborted) await onSuccess(result, signal);
    } catch (err) {
      if (!signal.aborted) setError(recoveryError(err, fallback));
    } finally {
      if (!signal.aborted) setPending(false);
    }
  }
  return { pending, error, setError, run };
}

export async function copyRecoveryOutput(
  text: string,
  field: RefObject<HTMLInputElement | HTMLTextAreaElement | null>,
  successMessage: string,
) {
  try {
    await navigator.clipboard.writeText(text);
    return successMessage;
  } catch {
    field.current?.select();
    return "Clipboard unavailable. Copy the selected text manually.";
  }
}

export function RecoveryAlert({
  children,
  preserveWhitespace = false,
}: {
  children: ReactNode;
  preserveWhitespace?: boolean;
}) {
  const className = preserveWhitespace
    ? "whitespace-pre-wrap break-words text-sm text-destructive"
    : "text-sm text-destructive";
  return (
    <p role="alert" className={className}>
      {children}
    </p>
  );
}

export function RecoveryDialogLayout({
  inline,
  onClose,
  closeDisabled = false,
  onCloseAutoFocus,
  heading,
  dialogTitle = heading.title,
  description,
  finished,
  actions,
  children,
}: {
  inline: boolean;
  onClose: () => void;
  closeDisabled?: boolean;
  onCloseAutoFocus?: ComponentProps<typeof DialogContent>["onCloseAutoFocus"];
  heading: { title: string; helpLabel: string; help: string; notice?: string };
  dialogTitle?: string;
  description: string;
  finished: boolean;
  actions: ReactNode;
  children: ReactNode;
}) {
  const content = (
    <>
      {inline ? (
        <div>
          <div className="flex items-center gap-1">
            <h2 className="text-sm font-semibold">{heading.title}</h2>
            <FieldHelp label={heading.helpLabel}>{heading.help}</FieldHelp>
          </div>
          {heading.notice && (
            <p className="mt-2 text-[13px] leading-relaxed text-muted-foreground">
              {heading.notice}
            </p>
          )}
        </div>
      ) : (
        <DialogHeader>
          <DialogTitle>{dialogTitle}</DialogTitle>
          <DialogDescription>{description}</DialogDescription>
        </DialogHeader>
      )}
      {children}
      <DialogFooter>
        {!inline && (
          <Button variant="outline" onClick={onClose} disabled={closeDisabled}>
            {finished ? "Close" : "Cancel"}
          </Button>
        )}
        {actions}
      </DialogFooter>
    </>
  );
  if (inline)
    return <div className="form-surface space-y-5 p-5 sm:p-6">{content}</div>;
  return (
    <Dialog
      open
      onOpenChange={(open) => {
        if (!open && !closeDisabled) onClose();
      }}
    >
      <DialogContent onCloseAutoFocus={onCloseAutoFocus}>
        {content}
      </DialogContent>
    </Dialog>
  );
}
