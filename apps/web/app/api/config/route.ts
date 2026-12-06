import { NextResponse } from 'next/server'

export const dynamic = 'force-dynamic'

export async function GET() {
  // Read the legacy name indirectly so Next.js does not replace it at build time.
  const legacyUrl = Reflect.get(process.env, 'NEXT_PUBLIC_API_URL')
  return NextResponse.json({
    apiUrl: process.env.VELLD_API_URL?.trim() || legacyUrl?.trim() || 'http://localhost:8080'
  })
}
