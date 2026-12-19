import { llmsText, pageMarkdown } from '@/lib/llms';
import { source } from '@/lib/source';

export const dynamic = 'force-static';
export const dynamicParams = false;

export function generateStaticParams() {
  return source.generateParams();
}

export async function GET(_request: Request, { params }: { params: Promise<{ slug?: string[] }> }) {
  const { slug } = await params;
  const page = source.getPage(slug);
  if (!page) return new Response('Not found', { status: 404 });

  return llmsText(await pageMarkdown(page));
}
