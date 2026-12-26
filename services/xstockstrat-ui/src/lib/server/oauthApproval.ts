import { createHmac, timingSafeEqual } from 'node:crypto';

export type OauthTxn =
  | { status: 'ok'; clientName: string; redirectHost: string }
  | { status: 'expired' }
  | { status: 'invalid' };

const INVALID = { status: 'invalid' } as const;

/**
 * Reads an authorization request signed by the agent (`payload.hex(hmac_sha256(JWT_SECRET, payload))`).
 * The signature is checked before anything is decoded; nothing from an unverified value is returned.
 */
export function readOauthTxn(raw: string | null, now: number): OauthTxn {
  const secret = process.env.JWT_SECRET;
  if (!raw || !secret) return INVALID;
  const dot = raw.lastIndexOf('.');
  if (dot < 0) return INVALID;
  const payload = raw.slice(0, dot);
  const given = Buffer.from(raw.slice(dot + 1));
  const expected = Buffer.from(createHmac('sha256', secret).update(payload).digest('hex'));
  if (given.length !== expected.length || !timingSafeEqual(given, expected)) return INVALID;

  let data: Record<string, unknown>;
  try {
    data = JSON.parse(Buffer.from(payload, 'base64url').toString('utf8'));
  } catch {
    return INVALID;
  }
  if (typeof data?.exp !== 'number') return INVALID;
  if (now >= data.exp) return { status: 'expired' };
  if (typeof data.client_name !== 'string' || typeof data.redirect_uri !== 'string') return INVALID;
  try {
    return {
      status: 'ok',
      clientName: data.client_name,
      redirectHost: new URL(data.redirect_uri).host,
    };
  } catch {
    return INVALID;
  }
}

/** The agent's approve endpoint, or null when AGENT_PUBLIC_URL is unset or not http(s). */
export function agentApproveUrl(agentPublicUrl: string | undefined): string | null {
  const base = (agentPublicUrl ?? '').replace(/\/+$/, '');
  if (!base || !/^https?:\/\//i.test(base)) return null;
  return `${base}/oauth/approve`;
}
