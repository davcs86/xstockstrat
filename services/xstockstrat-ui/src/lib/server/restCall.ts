/**
 * Calls one of the UI's own REST handlers from a page's load or action, as the page's request: its session
 * cookie and its trace id. The handler keeps its guard, its metric and its error mapping.
 */
export async function restCall<T>(
  handler: (req: Request) => Promise<Response>,
  event: { request: Request; url: URL },
  path: string,
  init: { method?: string; json?: unknown } = {},
): Promise<{ ok: boolean; status: number; data: T }> {
  const headers = new Headers(event.request.headers);
  headers.delete('content-length');
  headers.delete('content-type');
  if (init.json !== undefined) headers.set('content-type', 'application/json');
  const reply = await handler(
    new Request(new URL(path, event.url), {
      method: init.method ?? 'GET',
      headers,
      body: init.json === undefined ? undefined : JSON.stringify(init.json),
    }),
  );
  const data = (await reply.json().catch(() => ({}))) as T;
  return { ok: reply.ok, status: reply.status, data };
}
