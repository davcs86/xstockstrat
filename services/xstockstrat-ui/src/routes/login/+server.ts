import { redirect } from '@sveltejs/kit';
import type { RequestHandler } from './$types';

// The tenant kit's patterns link to /login and read a redirect to it as "signed out" (feature 391). The sign-in
// page itself stays at /auth/login, which the identity provider and the durable scenarios name.
export const GET: RequestHandler = ({ url }) => redirect(303, `/auth/login${url.search}`);
