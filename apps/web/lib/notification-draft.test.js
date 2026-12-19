import { expect, test } from "bun:test";
import { activeNotificationChanges } from "./notification-draft";

test("turning a channel off does not submit its hidden invalid draft", () => {
  expect(
    activeNotificationChanges(
      { webhook_url: "not-a-url" },
      { notify_email: false, notify_webhook: false },
    ),
  ).toEqual({});
});

test("saving email ignores a disabled webhook while keeping its draft available", () => {
  const draft = { email: "alerts@example.com", webhook_url: "not-a-url" };
  expect(
    activeNotificationChanges(draft, {
      notify_email: true,
      notify_webhook: false,
    }),
  ).toEqual({ email: "alerts@example.com" });
  expect(
    activeNotificationChanges(draft, {
      notify_email: false,
      notify_webhook: true,
    }),
  ).toEqual({ webhook_url: "not-a-url" });
  expect(draft.webhook_url).toBe("not-a-url");
});

test("disabled email settings do not block saving an enabled webhook", () => {
  expect(
    activeNotificationChanges(
      {
        email: "invalid",
        smtp_port: 0,
        webhook_url: "https://example.com/alerts",
      },
      { notify_email: false, notify_webhook: true },
    ),
  ).toEqual({ webhook_url: "https://example.com/alerts" });
});

test("both enabled channels include their edited settings, including explicit clears", () => {
  const draft = {
    email: "alerts@example.com",
    smtp_password: "",
    webhook_url: "",
  };
  expect(
    activeNotificationChanges(draft, {
      notify_email: true,
      notify_webhook: true,
    }),
  ).toEqual(draft);
});
