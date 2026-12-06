export function recoveryError(error: unknown, fallback: string) {
  if (error instanceof Error) {
    try {
      const response = JSON.parse(error.message);
      return typeof response?.message === "string" && response.message ? response.message : fallback;
    } catch {
      return error.message || fallback;
    }
  }
  return fallback;
}
