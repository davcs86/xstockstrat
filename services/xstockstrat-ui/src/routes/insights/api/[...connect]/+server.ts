import { dispatchConnect } from '@/lib/server/insightsBff';
import type { RequestHandler } from './$types';

export const GET: RequestHandler = ({ request }) => dispatchConnect(request);
export const POST: RequestHandler = ({ request }) => dispatchConnect(request);
