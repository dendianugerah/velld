import { ReactNode } from "react";
import Logo from "../ui/logo";
import { BookOpen } from "lucide-react";
import { BackupIllustration } from "@/components/ui/backup-illustration";

interface AuthLayoutProps {
  children: ReactNode;
  title: string;
  subtitle?: string;
}

export function AuthLayout({ children, title, subtitle }: AuthLayoutProps) {
  return (
    <div className="min-h-dvh bg-sidebar p-2 sm:p-3">
      <div className="workspace-panel flex min-h-[calc(100dvh-16px)] flex-col rounded-2xl border border-border bg-card sm:min-h-[calc(100dvh-24px)]">
        <header className="flex items-center justify-between gap-5 border-b border-border px-5 py-5 sm:px-8">
          <Logo />
          <a
            href="https://velld.vercel.app/docs"
            target="_blank"
            rel="noreferrer"
            className="inline-flex items-center gap-2 rounded-sm text-xs text-muted-foreground hover:text-foreground focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-4 focus-visible:outline-ring"
          >
            <BookOpen className="h-3.5 w-3.5" aria-hidden="true" />
            Documentation<span className="sr-only"> (opens in a new tab)</span>
          </a>
        </header>
        <main className="flex flex-1 items-center justify-center px-6 py-12">
          <div className="w-full max-w-[340px] space-y-7">
            <div className="flex flex-col items-center text-center">
              <BackupIllustration className="mb-5 w-[160px]" />
              <h1 className="text-[26px] font-semibold tracking-[-0.045em]">
                {title}
              </h1>
              {subtitle && (
                <p className="text-sm text-muted-foreground">{subtitle}</p>
              )}
            </div>
            {children}
          </div>
        </main>
      </div>
    </div>
  );
}
