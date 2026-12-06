import { expect, test } from "bun:test";
import { QueryClient, QueryObserver } from "@tanstack/react-query";
import { ApiError } from "@/lib/api-client";
import { connectionDetailState } from "./connection-utils";

test("connection detail survives list failure and a transient detail refetch failure", async () => {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const connection = { id: "db", name: "Canonical name" };
  const detail = new QueryObserver(client, { queryKey: ["connection", "db"], queryFn: () => connection });
  const list = new QueryObserver(client, {
    queryKey: ["connections"],
    queryFn: () => { throw new ApiError(503, "Unavailable"); },
  });
  try {
    const [loaded, failedList] = await Promise.all([detail.refetch(), list.refetch()]);
    expect(failedList.isError).toBe(true);
    expect(connectionDetailState(loaded, failedList.data)).toMatchObject({ kind: "ready", connection });
    expect(connectionDetailState(loaded, [{ id: "db", name: "Stale name", backup_enabled: true }]))
      .toMatchObject({ connection, schedule: { ...connection, backup_enabled: true } });

    detail.setOptions({ ...detail.options, queryFn: () => { throw new ApiError(503, "Unavailable"); } });
    const stale = await detail.refetch();
    expect(connectionDetailState(stale)).toMatchObject({ kind: "ready", connection, refreshFailed: true });
  } finally {
    client.clear();
  }
});

test("distinguishes a missing connection from a retryable initial failure", () => {
  expect(connectionDetailState({ isLoading: false, error: new ApiError(404, "Not found") }).kind).toBe("not-found");
  expect(connectionDetailState({ isLoading: false, error: new ApiError(503, "Unavailable") }).kind).toBe("retry");
});
