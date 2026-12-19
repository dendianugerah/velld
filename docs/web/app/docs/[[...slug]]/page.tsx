import { source } from '@/lib/source';
import { pageMarkdown } from '@/lib/llms';
import { findNeighbour, flattenTree, type PageTree } from 'fumadocs-core/server';
import { DocsBody } from 'fumadocs-ui/page';
import { ArrowLeft, ArrowRight, ChevronDown, ChevronRight } from 'lucide-react';
import Link from 'next/link';
import { notFound } from 'next/navigation';
import { createRelativeLink } from 'fumadocs-ui/mdx';
import { getMDXComponents } from '@/mdx-components';
import type { ReactNode } from 'react';
import styles from '../layout.module.css';
import { CopyPage } from '../copy-page';

const guideGroups: { title: ReactNode; pages: PageTree.Item[] }[] = [];
for (const node of source.pageTree.children) {
  if (node.type === 'separator') guideGroups.push({ title: node.name, pages: [] });
  else if (node.type === 'folder') guideGroups.push({ title: node.name, pages: flattenTree([node]) });
  else guideGroups.at(-1)?.pages.push(node);
}

export default async function Page(props: {
  params: Promise<{ slug?: string[] }>;
}) {
  const params = await props.params;
  const page = source.getPage(params.slug);
  if (!page) notFound();

  const MDXContent = page.data.body;
  const sections = page.data.toc.filter(item => item.depth === 2);
  const { previous, next } = findNeighbour(source.pageTree, page.url);
  const markdown = await pageMarkdown(page);
  const markdownHref = ['/markdown', ...page.slugs].join('/');
  const activeGroup = guideGroups.find(group => group.pages.some(item => item.url === page.url));
  const guideNav = (
    <nav aria-label="Documentation guides" className={styles.guideNav}>
      {guideGroups.filter(group => group.pages.length > 0).map(group => (
        <details key={group.pages[0].url} className={styles.guideGroup} open>
          <summary><ChevronRight size={14} aria-hidden="true" />{group.title}</summary>
          <ul>
            {group.pages.map(item => (
              <li key={item.url}>
                <Link href={item.url} aria-current={item.url === page.url ? 'page' : undefined}>{item.name}</Link>
              </li>
            ))}
          </ul>
        </details>
      ))}
    </nav>
  );

  return (
    <div className={styles.frame}>
      <aside className={styles.rail} key={`rail:${page.url}`}>{guideNav}</aside>
      <details className={styles.mobileNav} key={`mobile-nav:${page.url}`}>
        <summary>Browse docs <ChevronDown size={16} aria-hidden="true" /></summary>
        {guideNav}
      </details>
      <header className={styles.pageBar}>
        <nav aria-label="Breadcrumb" className={styles.breadcrumb}>
          <ol>
            {activeGroup && <li>{activeGroup.title}<ChevronRight size={13} aria-hidden="true" /></li>}
            <li aria-current="page">{page.data.title}</li>
          </ol>
        </nav>
        <CopyPage key={page.url} markdown={markdown} href={markdownHref} />
      </header>
      <article className={styles.article}>
        <h1>{page.data.title}</h1>
        <DocsBody className={styles.body}>
          <MDXContent components={getMDXComponents({ a: createRelativeLink(source, page) })} />
        </DocsBody>
        {(previous || next) && (
          <nav className={styles.pagination} aria-label="Previous and next guides">
            {previous && (
              <Link href={previous.url} rel="prev">
                <span>Previous</span>
                <strong><ArrowLeft size={14} aria-hidden="true" />{previous.name}</strong>
              </Link>
            )}
            {next && (
              <Link href={next.url} rel="next">
                <span>Next</span>
                <strong>{next.name}<ArrowRight size={14} aria-hidden="true" /></strong>
              </Link>
            )}
          </nav>
        )}
      </article>
      {sections.length > 0 && (
        <nav className={styles.toc} aria-label="On this page">
          <p className={styles.navLabel}>On this page</p>
          <ul>
            {sections.map(item => (
              <li key={item.url}><a href={item.url}>{item.title}</a></li>
            ))}
          </ul>
        </nav>
      )}
    </div>
  );
}

export async function generateStaticParams() {
  return source.generateParams();
}

export async function generateMetadata(props: {
  params: Promise<{ slug?: string[] }>;
}) {
  const params = await props.params;
  const page = source.getPage(params.slug);
  if (!page) notFound();

  return {
    title: page.data.title,
    description: page.data.description,
  };
}
