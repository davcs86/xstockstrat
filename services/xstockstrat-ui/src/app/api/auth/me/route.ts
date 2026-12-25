import { NextRequest, NextResponse } from 'next/server';
import { getSessionFromRequest, hasTradingScope } from '@/lib/auth';

// Exposes only non-sensitive role flags derived from the httpOnly session cookie, so client
// components can gate admin-only and live-trading UI. The backend stays the authority.
export async function GET(req: NextRequest) {
  const claims = await getSessionFromRequest(req);
  if (!claims) {
    return NextResponse.json({ isAdmin: false, canTrade: false }, { status: 401 });
  }
  return NextResponse.json({
    userId: claims.user_id,
    isAdmin: claims.roles?.includes('admin') ?? false,
    canTrade: hasTradingScope(claims.roles ?? []),
  });
}
