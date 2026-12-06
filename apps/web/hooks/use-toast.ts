"use client"

import * as React from "react"
import type * as ToastPrimitives from "@radix-ui/react-toast"

type ToasterToast = React.ComponentPropsWithoutRef<typeof ToastPrimitives.Root> & {
  id: string
  variant?: "default" | "destructive" | null
  title?: React.ReactNode
  description?: React.ReactNode
  action?: React.ReactElement
}

let count = 0
let toasts: ToasterToast[] = []
const listeners = new Set<(toasts: ToasterToast[]) => void>()

function setToasts(next: ToasterToast[]) {
  toasts = next
  listeners.forEach(listener => listener(toasts))
}

function dismiss(toastId?: string) {
  setToasts(toasts.map(t => (toastId === undefined || t.id === toastId ? { ...t, open: false } : t)))
}

function toast(props: Omit<ToasterToast, "id">) {
  const id = String(++count)
  setToasts([{ ...props, id, open: true, onOpenChange: open => { if (!open) dismiss(id) } }])
  return {
    id,
    dismiss: () => dismiss(id),
    update: (update: Partial<ToasterToast>) => setToasts(toasts.map(t => (t.id === id ? { ...t, ...update, id } : t))),
  }
}

export function useToast() {
  const [state, setState] = React.useState(toasts)
  React.useEffect(() => {
    listeners.add(setState)
    return () => { listeners.delete(setState) }
  }, [])
  return { toasts: state, toast, dismiss }
}
