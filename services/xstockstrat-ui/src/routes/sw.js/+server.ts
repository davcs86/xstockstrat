import worker from './worker.js?raw';
import type { RequestHandler } from './$types';

// A route, not a static file: the static handler sets no Cache-Control, and an updated worker must reach
// installed clients (feature 165).
export const GET: RequestHandler = () =>
  new Response(worker, {
    headers: { 'Content-Type': 'text/javascript; charset=utf-8', 'Cache-Control': 'no-cache' },
  });
