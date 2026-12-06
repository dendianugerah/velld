"use client";

import { useState } from "react";
import { Button } from "@cloudflare/kumo/components/button";
import { Bell, Cloud, LogOut, UserRound } from "lucide-react";
import { useProfile } from "@/hooks/use-profile";
import { logout } from "@/lib/helper";
import { PageHeader } from "@/components/layout/page-header";
import { SegmentedControl } from "@/components/ui/segmented-control";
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
  const { data: profile, isLoading } = useProfile();
  const [section, setSection] = useState<Section>("account");

  return (
    <>
      <PageHeader title="Settings" />
      <div className="mx-auto max-w-[840px]">
        <nav aria-label="Settings sections" className="mb-8">
          <SegmentedControl
            label="Settings section"
            value={section}
            onChange={setSection}
            options={sections.map(({ id, label, icon }) => ({
              value: id,
              label,
              icon,
            }))}
          />
        </nav>
        <div className="min-w-0 pb-8">
          <div hidden={section !== "account"}>
            <SettingsSection id="account" title="Account">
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
              <div className="mt-6 flex items-center justify-between gap-4 rounded-xl border px-5 py-4 sm:px-6">
                <h3 className="text-[13px] font-medium">Session</h3>
                <Button variant="secondary" onClick={logout}>
                  <LogOut className="h-4 w-4" aria-hidden="true" />
                  Sign out
                </Button>
              </div>
            </SettingsSection>
          </div>

          {/* Keep forms mounted so switching sections doesn't discard unsaved changes. */}
          <div hidden={section !== "storage"}>
            <S3StorageSettings />
          </div>
          <div hidden={section !== "notifications"}>
            <NotificationSettings />
          </div>
        </div>
      </div>
    </>
  );
}
