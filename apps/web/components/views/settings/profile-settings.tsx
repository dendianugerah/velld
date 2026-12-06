"use client";

import { useState } from "react";
import { Button } from "@cloudflare/kumo/components/button";
import { Bell, Cloud, LogOut, UserRound } from "lucide-react";
import { useProfile } from "@/hooks/use-profile";
import { logout } from "@/lib/helper";
import { PageHeader } from "@/components/layout/page-header";
import {
  navigationIconClass,
  navigationItemClass,
} from "@/components/layout/navigation-styles";
import { cn } from "@/lib/utils";
import { Skeleton } from "@/components/ui/skeleton";
import { NotificationSettings } from "./notification-settings";
import { S3StorageSettings } from "./s3-storage-settings";
import { SettingsCard, SettingsSection } from "./settings-section";

const sections = [
  { id: "account", label: "Account", icon: UserRound },
  { id: "storage", label: "Storage", icon: Cloud },
  { id: "notifications", label: "Notifications", icon: Bell },
] as const;

type Section = (typeof sections)[number]["id"];

export function ProfileSettings() {
  const { data: profile, isLoading, error, refetch } = useProfile();
  const [section, setSection] = useState<Section>("account");

  return (
    <>
      <PageHeader title="Settings" />
      <div className="mx-auto flex max-w-[1000px] flex-col gap-8 md:flex-row md:gap-12">
        <nav
          aria-label="Settings sections"
          className="flex shrink-0 flex-wrap gap-1 border-b pb-3 md:w-40 md:flex-col md:self-start md:border-0 md:pb-0 md:sticky md:top-8"
        >
          {sections.map(({ id, label, icon: Icon }) => (
            <button
              key={id}
              type="button"
              onClick={() => setSection(id)}
              aria-pressed={section === id}
              aria-controls={`settings-${id}`}
              className={cn(navigationItemClass(section === id), "shrink-0")}
            >
              <Icon
                className={navigationIconClass}
                strokeWidth={1.7}
                aria-hidden="true"
              />
              {label}
            </button>
          ))}
        </nav>
        <div className="min-w-0 flex-1 pb-8">
          <div id="settings-account" hidden={section !== "account"}>
            <SettingsSection
              id="account"
              title="Account"
              error={error}
              onRetry={() => {
                void refetch();
              }}
            >
              <SettingsCard className="flex items-center gap-4 space-y-0">
                <div
                  className="grid h-12 w-12 shrink-0 place-items-center rounded-xl border border-primary/15 bg-primary/5 text-primary"
                  aria-hidden="true"
                >
                  <UserRound className="h-5 w-5" strokeWidth={1.7} />
                </div>
                <div className="min-w-0">
                  <p className="text-xs text-muted-foreground">Username</p>
                  {isLoading ? (
                    <Skeleton className="mt-2 h-4 w-32" />
                  ) : (
                    <p className="mt-1 break-words text-sm font-medium">
                      {profile?.data?.username || "Unavailable"}
                    </p>
                  )}
                </div>
              </SettingsCard>
              <div className="mt-6 border-t pt-6">
                <Button variant="secondary" onClick={logout}>
                  <LogOut className="h-4 w-4" aria-hidden="true" />
                  Sign out
                </Button>
              </div>
            </SettingsSection>
          </div>

          {/* Keep forms mounted so switching sections doesn't discard unsaved changes. */}
          <div id="settings-storage" hidden={section !== "storage"}>
            <S3StorageSettings />
          </div>
          <div id="settings-notifications" hidden={section !== "notifications"}>
            <NotificationSettings />
          </div>
        </div>
      </div>
    </>
  );
}
