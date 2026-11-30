// C-12: user/role values are scenario one-offs from the shared wire-vector file; no domain fixture.
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { create, fromBinary, toBinary } from '@bufbuild/protobuf';
import {
  GetUserResponseSchema,
  ListUsersResponseSchema,
  Role,
  SetUserRolesRequestSchema,
} from '@xstockstrat/proto/identity/v1/identity_pb';
import { expect, test } from 'vitest';
import { rolesLabel } from './roleLabels';

type Vectors = {
  get_user_response: { hex: string };
  set_user_roles_request: { hex: string; user_id: string };
};

const V: Vectors = JSON.parse(
  readFileSync(
    fileURLToPath(
      new URL('../../../../scripts/testdata/identity-role-wire-vectors.json', import.meta.url),
    ),
    'utf8',
  ),
);
const bytes = (hex: string) => Uint8Array.from(Buffer.from(hex, 'hex'));

test('@AC-7 the GetUser view decodes identity-encoded {trader,viewer}', () => {
  const roles = fromBinary(GetUserResponseSchema, bytes(V.get_user_response.hex)).user?.roles ?? [];
  expect(roles).toEqual([Role.TRADER, Role.VIEWER]);
  expect(rolesLabel(roles)).toBe('Trader, Viewer');
});

test('@AC-7 the users table decodes the same bytes as a ListUsers response', () => {
  const roles = fromBinary(ListUsersResponseSchema, bytes(V.get_user_response.hex)).users[0].roles;
  expect(roles).toEqual([Role.TRADER, Role.VIEWER]);
  expect(rolesLabel(roles)).toBe('Trader, Viewer');
});

test('@AC-7 SetUserRoles for [Trader, Viewer] encodes to the bytes identity stores', () => {
  const req = create(SetUserRolesRequestSchema, {
    userId: V.set_user_roles_request.user_id,
    roles: [Role.TRADER, Role.VIEWER],
  });
  expect(Buffer.from(toBinary(SetUserRolesRequestSchema, req)).toString('hex')).toBe(
    V.set_user_roles_request.hex,
  );
});
