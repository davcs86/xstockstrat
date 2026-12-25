import { redirect } from '@sveltejs/kit';
import type { RequestHandler } from './$types';

// The app has no page of its own at the root: it opens on the trader desk.
export const GET: RequestHandler = () => redirect(307, '/trader');
