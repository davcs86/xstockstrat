import { Reply } from '@/lib/server/http';
import type { RequestHandler } from './$types';

export async function _GET() {
  return Reply.json({ status: 'ok', service: 'xstockstrat-ui/config-ui' });
}

export const GET: RequestHandler = () => _GET();
