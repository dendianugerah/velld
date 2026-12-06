export type Link = { path: string; hash: string };

const entities: Record<string, string> = { amp: "&", lt: "<", gt: ">", quot: '"', "#39": "'", "#x27": "'" };

function decode(value: string) {
  return value.replace(/&(amp|lt|gt|quot|#39|#x27);/g, (_, name: string) => entities[name]);
}

export function extractHtmlLinks(html: string) {
  return [...html.matchAll(/<a\b[^>]*?\shref=(?:"([^"]*)"|'([^']*)')/gi)].map((m) => decode(m[1] ?? m[2]));
}

export function extractIds(html: string) {
  return new Set([...html.matchAll(/\sid=(?:"([^"]*)"|'([^']*)')/gi)].map((m) => decode(m[1] ?? m[2])));
}

export function extractMarkdownLinks(text: string) {
  return [...text.matchAll(/\]\(\s*<?([^)\s>]+)>?(?:\s+"[^"]*")?\s*\)/g)].map((m) => m[1]);
}

export function resolveLink(href: string, from: string, origin: string, siteOrigins: string[] = []): Link | null {
  const trimmed = href.trim();
  if (!trimmed || /^(mailto|tel|javascript|data):/i.test(trimmed)) return null;
  let url: URL;
  try {
    url = new URL(trimmed, new URL(from, origin));
  } catch {
    return null;
  }
  if (siteOrigins.includes(url.origin)) url = new URL(url.pathname + url.search + url.hash, origin);
  if (url.origin !== origin) return null;
  const path = url.pathname.length > 1 ? url.pathname.replace(/\/+$/, "") : url.pathname;
  return { path, hash: decodeURIComponent(url.hash.slice(1)) };
}

export function markdownRouteFor(path: string) {
  if (path === "/docs") return "/markdown";
  return path.startsWith("/docs/") ? `/markdown${path.slice("/docs".length)}` : null;
}
