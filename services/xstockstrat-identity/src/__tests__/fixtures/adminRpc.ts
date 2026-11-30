// A call-builder helper (recording pool, admin call, RPC runner), not domain data, so no INVENTORY.md row.
import { IdentityServiceImpl } from '../../grpc/identityServiceImpl';
import { fakeConfig } from './fakeConfig';
import { callWith } from './sanCall';

// A pool that routes by SQL regex and records every call (sql + params), so tests can assert
// which queries fired, in order, and with what params — without a real DB.
export function routePool(routes: Array<{ re: RegExp; resp: any }>) {
  const calls: Array<{ sql: string; params?: any[] }> = [];
  const pool = {
    calls,
    async query(sql: string, params?: any[]) {
      calls.push({ sql, params });
      for (const r of routes) if (r.re.test(sql)) return r.resp;
      return { rows: [], rowCount: 0 };
    },
  };
  return pool;
}

export function makeAdminImpl(pool: any) {
  const config = fakeConfig();
  return new IdentityServiceImpl(pool, config);
}

export function adminCall(req: any, userId = 'admin-1') {
  return {
    ...callWith(undefined, { 'x-user-id': userId, 'x-access-scope': '4' }, true),
    request: req,
  };
}

export function runRpc(impl: any, method: string, call: any): Promise<{ err: any; resp: any }> {
  return new Promise((resolve) => {
    impl[method](call, (err: any, resp: any) => resolve({ err, resp }));
  });
}
