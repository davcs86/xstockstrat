// C-12: the txn cases come from the shared vector file (PLAT-23); URLs are scenario one-offs.
import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { agentApproveUrl, readOauthTxn } from './oauthApproval';

type Case = {
  name: string;
  txn: string;
  expected: 'ok' | 'invalid' | 'expired';
  client_name?: string;
  redirect_host?: string;
};
type Vectors = { key: string; now: number; approve_path: string; cases: Case[] };

const VECTORS: Vectors = JSON.parse(
  readFileSync(
    fileURLToPath(
      new URL('../../../../../scripts/testdata/oauth-txn-vectors.json', import.meta.url),
    ),
    'utf8',
  ),
);
const VALID = VECTORS.cases.find((c) => c.name === 'valid')!;
const validExp = (): number =>
  JSON.parse(Buffer.from(VALID.txn.split('.')[0], 'base64url').toString('utf8')).exp;

beforeEach(() => vi.stubEnv('JWT_SECRET', VECTORS.key));
afterEach(() => vi.unstubAllEnvs());

test.each(VECTORS.cases)('reads the $name case as the file says', (c) => {
  const read = readOauthTxn(c.txn, VECTORS.now);
  expect(read.status).toBe(c.expected);
  if (read.status === 'ok') {
    expect(read.clientName).toBe(c.client_name);
    expect(read.redirectHost).toBe(c.redirect_host);
  }
});

test('@AC-5 a request is expired from its exp second on', () => {
  const exp = validExp();
  expect(readOauthTxn(VALID.txn, exp - 1).status).toBe('ok');
  expect(readOauthTxn(VALID.txn, exp).status).toBe('expired');
  expect(readOauthTxn(VALID.txn, exp + 1).status).toBe('expired');
});

test.each([null, '', 'nodot', `${VALID.txn.split('.')[0]}.abc`])('reads %s as invalid', (raw) => {
  expect(readOauthTxn(raw, VECTORS.now).status).toBe('invalid');
});

test('reads a request signed with another key as invalid', () => {
  vi.stubEnv('JWT_SECRET', 'another-key');
  expect(readOauthTxn(VALID.txn, VECTORS.now).status).toBe('invalid');
});

test('reads every request as invalid while JWT_SECRET is unset', () => {
  vi.stubEnv('JWT_SECRET', '');
  expect(readOauthTxn(VALID.txn, VECTORS.now).status).toBe('invalid');
});

test.each(['https://x.test/agent', 'https://x.test/agent/'])(
  'builds the approve URL from %s',
  (base) => {
    expect(agentApproveUrl(base)).toBe(`https://x.test/agent${VECTORS.approve_path}`);
  },
);

test.each([undefined, '', 'javascript:x', 'x.test/agent'])(
  'builds no approve URL from %s',
  (base) => {
    expect(agentApproveUrl(base)).toBeNull();
  },
);
