import { describe, expect, test } from "bun:test";
import { extractHtmlLinks, extractIds, extractMarkdownLinks, markdownRouteFor, resolveLink } from "./docs-links";

const origin = "http://localhost:3001";

describe("extractHtmlLinks", () => {
  test("reads anchor hrefs and decodes entities", () => {
    const html = `<a class="x" href="/docs/restore">r</a><link href="/style.css"><a href='/docs?a=1&amp;b=2#top'>q</a>`;
    expect(extractHtmlLinks(html)).toEqual(["/docs/restore", "/docs?a=1&b=2#top"]);
  });
});

describe("extractIds", () => {
  test("collects element ids", () => {
    expect(extractIds(`<h2 id="enable-docker-features">x</h2><div data-id="no"></div>`)).toEqual(
      new Set(["enable-docker-features"]),
    );
  });
});

describe("extractMarkdownLinks", () => {
  test("reads inline links with optional titles", () => {
    const text = `- [Install](https://velld.vercel.app/docs/installation): How\n[a](/docs/restore "Restore") ![img](/x.png)`;
    expect(extractMarkdownLinks(text)).toEqual(["https://velld.vercel.app/docs/installation", "/docs/restore", "/x.png"]);
  });
});

describe("resolveLink", () => {
  test("maps the public site to the local server", () => {
    expect(resolveLink("https://velld.vercel.app/docs/restore#steps", "/llms.txt", origin, ["https://velld.vercel.app"])).toEqual({
      path: "/docs/restore",
      hash: "steps",
    });
  });

  test("resolves relative links and trims trailing slashes", () => {
    expect(resolveLink("restore/", "/docs/quick-start", origin)).toEqual({ path: "/docs/restore", hash: "" });
    expect(resolveLink("#top", "/docs", origin)).toEqual({ path: "/docs", hash: "top" });
  });

  test("skips external and non-http links", () => {
    expect(resolveLink("https://github.com/dendianugerah/velld", "/", origin)).toBeNull();
    expect(resolveLink("mailto:a@b.c", "/", origin)).toBeNull();
    expect(resolveLink("", "/", origin)).toBeNull();
  });
});

describe("markdownRouteFor", () => {
  test("maps docs pages to markdown routes", () => {
    expect(markdownRouteFor("/docs")).toBe("/markdown");
    expect(markdownRouteFor("/docs/features/compare-schema")).toBe("/markdown/features/compare-schema");
    expect(markdownRouteFor("/llms.txt")).toBeNull();
  });
});
