// Feature 371 Role wire contract. Static imports, no skip guard: a load failure must fail the suite.
import { describe, it } from 'node:test';
import assert from 'node:assert/strict';
import * as fs from 'node:fs';
import * as path from 'node:path';
import { IdentityServiceService, Role } from '@xstockstrat/proto/identity/v1/identity';
import { IdentityServiceImpl } from '../grpc/identityServiceImpl';
import { adminCall, routePool, runRpc } from './fixtures/adminRpc';
import { fakeConfig } from './fixtures/fakeConfig';
import { callWith } from './fixtures/sanCall';
import { USER_ROW } from './fixtures/users';

const V = JSON.parse(
  fs.readFileSync(
    path.resolve(__dirname, '../../../../scripts/testdata/identity-role-wire-vectors.json'),
    'utf8',
  ),
);
const svc = IdentityServiceService;
const goldenBytes = (hex: string) => Buffer.from(hex, 'hex');
const userRows = (roles: string[]) => ({ rows: [{ ...USER_ROW, roles }], rowCount: 1 });
const implWith = (pool: ReturnType<typeof routePool>, config = fakeConfig()) =>
  new IdentityServiceImpl(
    pool as unknown as ConstructorParameters<typeof IdentityServiceImpl>[0],
    config,
  );

describe('Role crosses the generated codec (feature 371)', () => {
  it('@AC-1 ResolveExternalIdentity encodes stored {admin,trader} as the golden bytes', async () => {
    const pool = routePool([
      {
        re: /FROM identity\.external_identities/,
        resp: { rows: [{ user_id: 'u1', roles: ['admin', 'trader'], is_active: true }] },
      },
    ]);
    const impl = implWith(pool, fakeConfig({ strings: { 'auth.mode': 'both' } }));
    const { err, resp } = await runRpc(impl, 'resolveExternalIdentity', {
      ...callWith('DNS:xstockstrat-agent'),
      request: { issuer: 'https://auth.example.test', subject: 'sso-subject-1' },
    });
    assert.equal(err, null);
    assert.equal(
      svc.resolveExternalIdentity.responseSerialize(resp).toString('hex'),
      V.resolve_external_identity_response.hex,
    );
  });

  it('@AC-2 GetUser encodes stored {trader,viewer} as the golden bytes', async () => {
    const pool = routePool([
      { re: /FROM identity\.users WHERE user_id/, resp: userRows(['trader', 'viewer']) },
    ]);
    const impl = implWith(pool);
    const { err, resp } = await runRpc(impl, 'getUser', adminCall({ userId: 'u1' }));
    assert.equal(err, null);
    assert.equal(svc.getUser.responseSerialize(resp).toString('hex'), V.get_user_response.hex);
  });

  it('FR-1 an unknown stored role string encodes as ROLE_UNSPECIFIED, never -1', async () => {
    const pool = routePool([
      { re: /FROM identity\.users WHERE user_id/, resp: userRows(['trader', 'constructor']) },
    ]);
    const impl = implWith(pool);
    const { err, resp } = await runRpc(impl, 'getUser', adminCall({ userId: 'u1' }));
    assert.equal(err, null);
    const bytes = svc.getUser.responseSerialize(resp);
    assert.deepEqual(svc.getUser.responseDeserialize(bytes).user?.roles, [
      Role.ROLE_TRADER,
      Role.ROLE_UNSPECIFIED,
    ]);
    assert.ok(bytes.toString('hex').includes('1a020200'));
    assert.ok(!bytes.toString('hex').includes('ffffffff'));
  });

  it('@AC-3 SetUserRoles stores the roles decoded from the golden request bytes', async () => {
    const req = svc.setUserRoles.requestDeserialize(goldenBytes(V.set_user_roles_request.hex));
    const pool = routePool([
      { re: /UPDATE identity\.users SET roles/, resp: userRows(['trader', 'viewer']) },
    ]);
    const impl = implWith(pool);
    const { err } = await runRpc(impl, 'setUserRoles', adminCall(req));
    assert.equal(err, null);
    const update = pool.calls.find((c) => /UPDATE identity\.users SET roles/.test(c.sql))!;
    assert.deepEqual(update.params![1], ['trader', 'viewer']);
    assert.equal(update.params![2], false);
  });

  it('FR-2 ROLE_UNSPECIFIED and UNRECOGNIZED are never written', async () => {
    const pool = routePool([
      { re: /UPDATE identity\.users SET roles/, resp: userRows(['trader']) },
    ]);
    const impl = implWith(pool);
    await runRpc(
      impl,
      'setUserRoles',
      adminCall({
        userId: 'u1',
        roles: [Role.ROLE_UNSPECIFIED, Role.ROLE_TRADER, Role.UNRECOGNIZED],
      }),
    );
    const update = pool.calls.find((c) => /UPDATE identity\.users SET roles/.test(c.sql))!;
    assert.deepEqual(update.params![1], ['trader']);
  });

  it('@AC-4 CreateUser stores the roles decoded from the golden request bytes', async () => {
    const req = svc.createUser.requestDeserialize(goldenBytes(V.create_user_request.hex));
    const pool = routePool([{ re: /INSERT INTO identity\.users/, resp: userRows(['viewer']) }]);
    const impl = implWith(pool);
    const { err } = await runRpc(impl, 'createUser', adminCall(req));
    assert.equal(err, null);
    const insert = pool.calls.find((c) => /INSERT INTO identity\.users/.test(c.sql))!;
    assert.deepEqual(insert.params![2], ['viewer']);
  });
});
