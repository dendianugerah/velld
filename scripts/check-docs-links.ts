import { extractHtmlLinks, extractIds, extractMarkdownLinks, markdownRouteFor, resolveLink, type Link } from "./docs-links";

const port = Number(process.env.DOCS_PORT ?? 3911);
const origin = `http://127.0.0.1:${port}`;
const siteOrigins = ["https://velld.vercel.app"];
const seeds = ["/", "/docs", "/llms.txt", "/llms-full.txt"];

const server = Bun.spawn(["bun", "run", "start", "--port", String(port), "--hostname", "127.0.0.1"], {
  cwd: new URL("../docs/web", import.meta.url).pathname,
  stdout: "ignore",
  stderr: "inherit",
});

async function waitForServer() {
  for (let attempt = 0; attempt < 60; attempt++) {
    try {
      if ((await fetch(origin)).ok) return;
    } catch {}
    await Bun.sleep(500);
  }
  throw new Error(`docs server did not start on ${origin}; run "bun run build:docs" first`);
}

type Page = { status: number; type: string; body: string };
const pages = new Map<string, Page>();
const refs: { link: Link; from: string }[] = [];
const errors: string[] = [];

async function load(path: string) {
  const response = await fetch(origin + path, { redirect: "follow" });
  const page = { status: response.status, type: response.headers.get("content-type") ?? "", body: await response.text() };
  pages.set(path, page);
  return page;
}

async function crawl() {
  const queue = [...seeds];
  const seen = new Set(queue);
  const enqueue = (path: string) => {
    if (!seen.has(path)) {
      seen.add(path);
      queue.push(path);
    }
  };

  while (queue.length) {
    const path = queue.shift()!;
    const page = await load(path);
    if (page.status !== 200) continue;
    const isHtml = page.type.includes("text/html");
    const hrefs = isHtml ? extractHtmlLinks(page.body) : extractMarkdownLinks(page.body);
    for (const href of hrefs) {
      const link = resolveLink(href, path, origin, siteOrigins);
      if (!link || link.path.startsWith("/_next/")) continue;
      refs.push({ link, from: path });
      enqueue(link.path);
    }
    const markdown = markdownRouteFor(path);
    if (isHtml && markdown) {
      refs.push({ link: { path: markdown, hash: "" }, from: path });
      enqueue(markdown);
    }
  }
}

function verify() {
  for (const { link, from } of refs) {
    const target = pages.get(link.path);
    if (!target || target.status !== 200) {
      errors.push(`${from} -> ${link.path}: HTTP ${target?.status ?? "not fetched"}`);
    } else if (link.hash && target.type.includes("text/html") && !extractIds(target.body).has(link.hash)) {
      errors.push(`${from} -> ${link.path}#${link.hash}: missing anchor`);
    }
  }

  const docs = [...pages.keys()].filter((path) => markdownRouteFor(path) && pages.get(path)!.type.includes("text/html"));
  const llms = pages.get("/llms.txt")?.body ?? "";
  for (const path of docs) {
    const markdown = pages.get(markdownRouteFor(path)!);
    if (!markdown?.type.includes("text/plain") || !markdown.body.startsWith("# ")) {
      errors.push(`${markdownRouteFor(path)}: expected a Markdown page`);
    }
    if (!llms.includes(`${siteOrigins[0]}${path})`)) errors.push(`/llms.txt: missing ${path}`);
  }
  return docs.length;
}

try {
  await waitForServer();
  await crawl();
  const docs = verify();
  if (docs === 0) errors.push("no documentation pages found");
  if (errors.length) {
    console.error(`Found ${errors.length} broken docs link(s):\n${[...new Set(errors)].map((e) => `  ${e}`).join("\n")}`);
    process.exitCode = 1;
  } else {
    console.log(`Checked ${pages.size} routes, ${refs.length} links and ${docs} Markdown pages.`);
  }
} finally {
  server.kill();
}
