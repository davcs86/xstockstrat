import { Pool, PoolClient } from 'pg';
import * as crypto from 'crypto';
import { v4 as uuidv4 } from 'uuid';
import * as jwt from 'jsonwebtoken';
import * as bcrypt from 'bcrypt';
import { ConfigWatcher } from '../services/configWatcher';
import { getLogger } from '../services/logger';
import { userIdFrom, hasAdminAccessScope, ADMIN_SCOPE_ERROR } from './authz';
import { LedgerAudit, NOOP_LEDGER_AUDIT } from './ledgerAudit';
import { hasPeerSan, listAdminUserIds } from './adminDirectory';
import {
  EXTERNAL_IDENTITIES_ISSUER_USER_KEY,
  EXTERNAL_IDENTITIES_PKEY,
  EXTERNAL_IDENTITY_PEER_SANS,
  ExternalIdentityRpc,
  peerDenied,
} from './externalIdentity';
import { readAuthMode } from '../authMode';
import { Role } from '@xstockstrat/proto/identity/v1/identity';
import {
  recordExchangeFailure,
  recordLinkFailure,
  recordLoginFailure,
  recordRefreshRejection,
  recordRevokeUnverifiable,
  recordValidateFailure,
  ValidateFailureReason,
} from '../telemetry';

const log = getLogger('identity:impl');

let jwtSecretMissingLogged = false;

// Reads the env var, not the jwtSecret getter, because the getter throws when it is unset.
function validateFailureReason(err: any): ValidateFailureReason {
  if (!process.env.JWT_SECRET) return 'secret_missing';
  if (err?.name === 'TokenExpiredError') return 'expired';
  if (err?.name === 'JsonWebTokenError' || err?.name === 'NotBeforeError') return 'invalid';
  return 'other';
}

// ts-proto stringEnums: Role is the string member and roleToNumber encodes a non-member as -1.
// An unknown stored string maps to ROLE_UNSPECIFIED; UNSPECIFIED/UNRECOGNIZED are never written.
const ROLE_ENUM_TO_STRING = new Map<Role, string>([
  [Role.ROLE_ADMIN, 'admin'],
  [Role.ROLE_TRADER, 'trader'],
  [Role.ROLE_VIEWER, 'viewer'],
]);
const ROLE_STRING_TO_ENUM = new Map<string, Role>([...ROLE_ENUM_TO_STRING].map(([r, s]) => [s, r]));

function rolesToStrings(roles: Role[] | undefined): string[] {
  return (roles ?? []).map((r) => ROLE_ENUM_TO_STRING.get(r)).filter((s): s is string => s !== undefined);
}

function stringsToRoles(roles: string[] | undefined): Role[] {
  return (roles ?? []).map((s) => ROLE_STRING_TO_ENUM.get(s) ?? Role.ROLE_UNSPECIFIED);
}

// The bcrypt hash of the string "admin" seeded as the default admin by migration
// 002_seed_admin — safe for local dev only, but the migration runs unconditionally in every
// environment. Migration 002 is already applied and must not be edited, so this known credential
// is neutralized in code: authenticateUser refuses any account still carrying it in production,
// forcing an operator to rotate it (scripts/manage-users.py reset-password) before login works.
export const SEED_ADMIN_PASSWORD_HASH =
  '$2b$10$qLw/k7U.sIgBzT67i/VsJOi.TZqxmIgJWAAV3YW4aR4DAm.IExWWm';

// isBlockedDefaultAdmin reports whether a login must be refused because it targets an account
// still carrying the committed default-admin seed hash in a production deployment. Dev/staging
// (APPLICATION_ENV != 'production') keep the convenience login.
export function isBlockedDefaultAdmin(passwordHash: string, appEnv: string | undefined): boolean {
  return (appEnv ?? 'development') === 'production' && passwordHash === SEED_ADMIN_PASSWORD_HASH;
}

interface PasswordUser {
  user_id: string;
  email: string;
  password_hash: string;
  roles: string[] | null;
  is_active: boolean;
}
type PasswordCheck =
  | { ok: true; user: PasswordUser }
  | { ok: false; reason: 'unknown' | 'inactive' | 'bad_password' }
  | { ok: false; reason: 'blocked_default_admin'; user_id: string };

// Every argument is required: the reply shape of AuthenticateUser and RefreshToken (D-122).
export function sessionResponse(
  minted: { accessToken: string; issuedAt: number; expiresAt: number },
  refreshToken: string,
  claims: { userId: string; email: string; roles: string[] | null },
) {
  return {
    accessToken: minted.accessToken,
    refreshToken,
    expiresAt: secondsToDate(minted.expiresAt),
    claims: {
      userId: claims.userId,
      email: claims.email,
      roles: claims.roles ?? [],
      issuedAt: secondsToDate(minted.issuedAt),
      expiresAt: secondsToDate(minted.expiresAt),
    },
  };
}

function toUserView(row: any) {
  return {
    userId: row.user_id,
    email: row.email,
    roles: stringsToRoles(row.roles ?? []),
    isActive: row.is_active,
    createdAt: new Date(row.created_at),
  };
}

// Timestamp response fields must carry JS `Date` instances, not `{ seconds }` objects —
// ts-proto's grpc-js encoder calls `.getTime()` and otherwise throws an uncatchable INTERNAL error.
function secondsToDate(seconds: number): Date {
  return new Date(seconds * 1000);
}

// ── User-metadata helpers (shared by self + admin RPCs) ──────────────────────
// One row→proto mapper, one SELECT, one SET-builder so the self and admin metadata
// paths cannot drift (a new column added in one place is added for both).
const METADATA_COLUMNS = 'user_id, email, phone, display_name, metadata, metadata_updated_at';

// Emits all six keys unconditionally (`?? undefined` shape, never conditional-spread) so a
// projection-parity test can assert an exact key set against the proto message fields.
function rowToUserMetadata(r: any) {
  return {
    userId: r.user_id,
    email: r.email,
    phone: r.phone ?? undefined,
    displayName: r.display_name ?? undefined,
    metadata: r.metadata ? JSON.parse(JSON.stringify(r.metadata)) : {},
    metadataUpdatedAt: r.metadata_updated_at ? new Date(r.metadata_updated_at) : undefined,
  };
}

async function selectUserMetadata(pool: Pool, userId: string): Promise<any[]> {
  const result = await pool.query(
    `SELECT ${METADATA_COLUMNS} FROM identity.users WHERE user_id = $1`,
    [userId],
  );
  return result.rows;
}

// Dynamic SET clause from present optional fields (ts-proto camelCase presence). The emptiness
// check stays in each handler so self and admin behave identically.
function buildMetadataSet(req: any): { sets: string[]; params: any[] } {
  const sets: string[] = [];
  const params: any[] = [];
  let idx = 1;
  if (req.phone !== undefined) { sets.push(`phone = $${idx++}`); params.push(req.phone); }
  if (req.displayName !== undefined) { sets.push(`display_name = $${idx++}`); params.push(req.displayName); }
  if (req.metadata !== undefined) { sets.push(`metadata = $${idx++}`); params.push(JSON.stringify(req.metadata)); }
  return { sets, params };
}

// Map known Postgres SQLSTATEs to gRPC status. 23514 (the users_metadata_size CHECK, migration 006)
// is a client error, not INTERNAL — shared by createUser + both metadata write paths.
function mapDbError(err: any): { code: number; message: string } {
  if (err?.code === '23505') return { code: 6, message: 'user already exists' };
  if (err?.code === '23514') return { code: 3, message: 'metadata exceeds 8KB limit' };
  return { code: 13, message: err?.message };
}

export class IdentityServiceImpl {
  constructor(
    private readonly pool: Pool,
    private readonly config: ConfigWatcher,
    // Optional best-effort audit sink; defaults to no-op for tests.
    private readonly audit: LedgerAudit = NOOP_LEDGER_AUDIT,
  ) {}

  private get jwtSecret(): string {
    // JWT signing key is env-only, never a config-service key (IDENTITY-1).
    const secret = process.env.JWT_SECRET;
    if (!secret) {
      throw new Error('JWT_SECRET environment variable is required but not set. See .env.example.');
    }
    return secret;
  }

  private get accessTtlSeconds(): number {
    return this.config.getInt('jwt.access_ttl_seconds', 900);
  }

  private get refreshTtlSeconds(): number {
    return this.config.getInt('jwt.refresh_ttl_seconds', 2592000);
  }

  // Records no metric and logs nothing: each caller maps the reason to its own reply (D-102).
  private async verifyPassword(
    selector: { email: string } | { userId: string },
    password: string,
  ): Promise<PasswordCheck> {
    const [column, value] = 'email' in selector ? ['email', selector.email] : ['user_id', selector.userId];
    const result = await this.pool.query(
      `SELECT user_id, email, password_hash, roles, is_active FROM identity.users WHERE ${column} = $1`,
      [value]
    );
    if (result.rows.length === 0) return { ok: false, reason: 'unknown' };
    const user: PasswordUser = result.rows[0];
    if (!user.is_active) return { ok: false, reason: 'inactive' };
    if (isBlockedDefaultAdmin(user.password_hash, process.env.APPLICATION_ENV)) {
      return { ok: false, reason: 'blocked_default_admin', user_id: user.user_id };
    }
    if (!(await bcrypt.compare(password, user.password_hash))) return { ok: false, reason: 'bad_password' };
    return { ok: true, user };
  }

  /**
   * AuthenticateUser — validates credentials, returns JWT pair.
   */
  async authenticateUser(call: any, callback: any) {
    const { email, password } = call.request;
    if (!email || !password) {
      recordLoginFailure('missing_fields');
      return callback({ code: 3, message: 'email and password required' });
    }
    if (readAuthMode(this.config) === 'oidc') {
      recordLoginFailure('password_login_disabled');
      return callback({ code: 7, message: 'password login disabled' });
    }
    try {
      const check = await this.verifyPassword({ email }, password);
      if (!('user' in check)) {
        if (check.reason === 'blocked_default_admin') {
          // Production refuses the committed default-admin seed credential until it is rotated.
          log.warn(
            'Refused default seed-admin login in production; rotate its password via scripts/manage-users.py reset-password',
            { user_id: check.user_id }
          );
          recordLoginFailure('blocked_default_admin');
        } else {
          recordLoginFailure(check.reason === 'bad_password' ? 'bad_password' : 'unknown_or_inactive');
        }
        return callback({ code: 16, message: 'invalid credentials' });
      }
      const { user } = check;

      const minted = this.mintAccessToken(user.user_id, email, user.roles);
      const refreshToken = await this.issueRefreshToken(user.user_id);

      log.info('User authenticated', { userId: user.user_id });
      callback(null, sessionResponse(minted, refreshToken, { userId: user.user_id, email, roles: user.roles }));
    } catch (err: any) {
      recordLoginFailure('internal');
      log.error('authenticateUser failed', { error: err.message });
      callback({ code: 13, message: err.message });
    }
  }

  /**
   * ValidateToken — verifies JWT signature and expiry, returns claims.
   */
  async validateToken(call: any, callback: any) {
    const { token } = call.request;
    if (!token) {
      recordValidateFailure('missing_token');
      return callback({ code: 3, message: 'token required' });
    }
    try {
      const decoded = (jwt as any).verify(token, this.jwtSecret, { algorithms: ['HS256'] }) as any;
      callback(null, {
        userId: decoded.user_id ?? '',
        email: decoded.email ?? '',
        roles: decoded.roles ?? [],
        issuedAt: secondsToDate(decoded.issued_at ?? Math.floor(Date.now() / 1000)),
        expiresAt: secondsToDate(decoded.expires_at ?? decoded.exp ?? 0),
        aud: decoded.aud ?? '',
      });
    } catch (err: any) {
      const reason = validateFailureReason(err);
      recordValidateFailure(reason);
      if (reason === 'secret_missing' && !jwtSecretMissingLogged) {
        jwtSecretMissingLogged = true;
        log.error('ValidateToken: JWT secret missing');
      }
      callback({ code: 16, message: 'invalid or expired token' });
    }
  }

  /**
   * RefreshToken — validates refresh token, rotates it, issues new JWT pair.
   */
  async refreshToken(call: any, callback: any) {
    const { refreshToken } = call.request;
    if (!refreshToken) return callback({ code: 3, message: 'refreshToken required' });

    const tokenHash = crypto.createHash('sha256').update(refreshToken).digest('hex');
    try {
      const rotated = await this.rotateRefreshToken(tokenHash, false);
      if (!rotated) {
        recordRefreshRejection('first_party');
        return callback({ code: 16, message: 'invalid or expired refresh token' });
      }
      const { user_id, email, roles } = rotated.row;
      const newRefreshToken = rotated.refreshToken;

      const minted = this.mintAccessToken(user_id, email, roles);

      log.info('Token refreshed', { userId: user_id });
      callback(null, sessionResponse(minted, newRefreshToken, { userId: user_id, email, roles }));
    } catch (err: any) {
      log.error('refreshToken failed', { error: err.message });
      callback({ code: 13, message: err.message });
    }
  }

  /**
   * RevokeToken — revokes all active refresh tokens for the token's owner.
   */
  async revokeToken(call: any, callback: any) {
    const { token } = call.request;
    if (!token) return callback(null, { success: true });
    try {
      const secret = this.jwtSecret;
      let decoded: any;
      try {
        // Expired tokens must still revoke, so expiry is ignored; the signature never is.
        decoded = (jwt as any).verify(token, secret, { ignoreExpiration: true, algorithms: ['HS256'] });
      } catch (verifyErr: any) {
        recordRevokeUnverifiable();
        log.warn('RevokeToken: unverifiable token ignored', { errorName: verifyErr?.name });
        return callback(null, { success: true });
      }
      if (decoded?.user_id) {
        await this.pool.query(
          'UPDATE identity.refresh_tokens SET revoked_at = NOW() WHERE user_id = $1 AND revoked_at IS NULL',
          [decoded.user_id]
        );
        log.info('Tokens revoked', { userId: decoded.user_id });
      }
      callback(null, { success: true });
    } catch (err: any) {
      callback({ code: 13, message: err.message });
    }
  }

  // ── OAuth 2.1 authorization-server backend ───────────

  /**
   * `aud` is written only when an OAuth caller passes an audience, so first-party tokens carry none
   * (IDENTITY-4). JWT claim names are snake_case internal fields, not proto fields.
   */
  private mintAccessToken(
    userId: string,
    email: string,
    roles: string[],
    audience?: string,
  ): { accessToken: string; expiresIn: number; issuedAt: number; expiresAt: number } {
    const now = Math.floor(Date.now() / 1000);
    const expiresAt = now + this.accessTtlSeconds;
    const claimsPayload: Record<string, unknown> = {
      user_id: userId,
      email,
      roles: roles ?? [],
      issued_at: now,
      expires_at: expiresAt,
    };
    if (audience !== undefined) claimsPayload.aud = audience;
    const accessToken = (jwt as any).sign(claimsPayload, this.jwtSecret, {
      expiresIn: this.accessTtlSeconds,
    });
    return { accessToken, expiresIn: this.accessTtlSeconds, issuedAt: now, expiresAt };
  }

  /**
   * Insert a fresh rotating refresh token; returns the raw token. Optional clientId tags it
   * with the minting OAuth client (NULL for first-party sessions) for authorized-app listing.
   */
  private async issueRefreshToken(
    userId: string,
    clientId?: string,
    db: Pool | PoolClient = this.pool,
  ): Promise<string> {
    const refreshToken = uuidv4();
    const refreshTokenHash = crypto.createHash('sha256').update(refreshToken).digest('hex');
    await db.query(
      `INSERT INTO identity.refresh_tokens (user_id, token_hash, expires_at, client_id)
       VALUES ($1, $2, NOW() + ($3 || ' seconds')::interval, $4)`,
      [userId, refreshTokenHash, this.refreshTtlSeconds, clientId ?? null]
    );
    return refreshToken;
  }

  /**
   * Single-use rotation: the conditional claim (`revoked_at IS NULL`) lets exactly one concurrent
   * caller win, and the successor is inserted in the same transaction so a failure revokes nothing.
   */
  private async rotateRefreshToken(
    tokenHash: string,
    touchLastUsed: boolean,
  ): Promise<{ row: any; refreshToken: string } | null> {
    const client = await this.pool.connect();
    try {
      await client.query('BEGIN');
      const claim = await client.query(
        `UPDATE identity.refresh_tokens rt
         SET revoked_at = NOW()${touchLastUsed ? ', last_used_at = NOW()' : ''}
         FROM identity.users u
         WHERE u.user_id = rt.user_id
           AND rt.token_hash = $1
           AND rt.revoked_at IS NULL
           AND rt.expires_at > NOW()
           AND u.is_active = true
         RETURNING rt.user_id, rt.client_id, u.email, u.roles`,
        [tokenHash]
      );
      if (claim.rows.length === 0) {
        await client.query('ROLLBACK');
        return null;
      }
      const row = claim.rows[0];
      // Carry the OAuth client_id forward so the rotated token stays listable/revocable.
      const refreshToken = await this.issueRefreshToken(row.user_id, row.client_id ?? undefined, client);
      await client.query('COMMIT');
      return { row, refreshToken };
    } catch (err) {
      await client.query('ROLLBACK').catch(() => undefined);
      throw err;
    } finally {
      client.release();
    }
  }

  /**
   * Single-use auth-code redemption: the conditional claim lets exactly one concurrent caller win,
   * and the refresh token is inserted in the same transaction so a failure consumes nothing.
   */
  private async redeemAuthCode(codeHash: string, userId: string, clientId: string): Promise<string | null> {
    const client = await this.pool.connect();
    try {
      await client.query('BEGIN');
      const claim = await client.query(
        `UPDATE identity.oauth_auth_codes SET consumed_at = NOW()
         WHERE code = $1 AND consumed_at IS NULL AND expires_at > NOW()
         RETURNING code`,
        [codeHash]
      );
      if (claim.rows.length === 0) {
        await client.query('ROLLBACK');
        return null;
      }
      const refreshToken = await this.issueRefreshToken(userId, clientId, client);
      await client.query('COMMIT');
      return refreshToken;
    } catch (err) {
      await client.query('ROLLBACK').catch(() => undefined);
      throw err;
    } finally {
      client.release();
    }
  }

  /**
   * RegisterOAuthClient — RFC 7591 Dynamic Client Registration (public client, no secret).
   */
  async registerOAuthClient(call: any, callback: any) {
    const redirectUris: string[] = call.request.redirectUris ?? [];
    const clientName: string = call.request.clientName ?? '';
    if (redirectUris.length === 0) {
      return callback({ code: 3, message: 'at least one redirect_uri is required' });
    }
    // Every redirect URI must be https:// (the agent edge may tighten further).
    for (const uri of redirectUris) {
      if (!uri.startsWith('https://')) {
        return callback({ code: 3, message: 'redirect_uris must use https' });
      }
    }
    const clientId = `oauthc_${crypto.randomBytes(16).toString('hex')}`;
    try {
      await this.pool.query(
        `INSERT INTO identity.oauth_clients (client_id, redirect_uris, client_name)
         VALUES ($1, $2, $3)`,
        [clientId, redirectUris, clientName || null]
      );
      log.info('OAuth client registered', { clientId });
      callback(null, {
        clientId,
        redirectUris,
        clientName,
        createdAt: new Date(),
      });
    } catch (err: any) {
      log.error('registerOAuthClient failed', { error: err.message });
      callback({ code: 13, message: err.message });
    }
  }

  /**
   * GetOAuthClient — look up a registered client (used by the agent for exact-redirect validation).
   */
  async getOAuthClient(call: any, callback: any) {
    const { clientId } = call.request;
    if (!clientId) return callback({ code: 3, message: 'client_id required' });
    try {
      const result = await this.pool.query(
        'SELECT client_id, redirect_uris, client_name, created_at FROM identity.oauth_clients WHERE client_id = $1',
        [clientId]
      );
      if (result.rows.length === 0) return callback({ code: 5, message: 'client not found' });
      const r = result.rows[0];
      callback(null, {
        clientId: r.client_id,
        redirectUris: r.redirect_uris ?? [],
        clientName: r.client_name ?? '',
        createdAt: new Date(r.created_at),
      });
    } catch (err: any) {
      callback({ code: 13, message: err.message });
    }
  }

  /**
   * IssueAuthCode — mint a single-use authorization code bound to the PKCE challenge and an
   * exact-matched redirect URI. Stores the SHA-256 hash of the code (60s TTL).
   */
  async issueAuthCode(call: any, callback: any) {
    const { userId, clientId, redirectUri, codeChallenge, resource } = call.request;
    if (!userId || !clientId || !redirectUri || !codeChallenge) {
      return callback({ code: 3, message: 'user_id, client_id, redirect_uri, code_challenge required' });
    }
    try {
      const clientRes = await this.pool.query(
        'SELECT redirect_uris FROM identity.oauth_clients WHERE client_id = $1',
        [clientId]
      );
      if (clientRes.rows.length === 0) return callback({ code: 5, message: 'client not found' });
      const registered: string[] = clientRes.rows[0].redirect_uris ?? [];
      if (!registered.includes(redirectUri)) {
        return callback({ code: 3, message: 'redirect_uri does not match a registered uri' });
      }
      const rawCode = crypto.randomBytes(32).toString('hex');
      const codeHash = crypto.createHash('sha256').update(rawCode).digest('hex');
      await this.pool.query(
        `INSERT INTO identity.oauth_auth_codes
           (code, client_id, user_id, redirect_uri, code_challenge, resource, expires_at)
         VALUES ($1, $2, $3, $4, $5, $6, NOW() + interval '60 seconds')`,
        [codeHash, clientId, userId, redirectUri, codeChallenge, resource || null]
      );
      log.info('OAuth auth code issued', { clientId, userId });
      callback(null, { code: rawCode });
    } catch (err: any) {
      log.error('issueAuthCode failed', { error: err.message });
      callback({ code: 13, message: err.message });
    }
  }

  /**
   * ExchangeAuthCode — verify PKCE (S256), single-use + TTL + exact redirect/client match, then
   * mint an audience-bound access JWT and a rotating refresh token.
   */
  async exchangeAuthCode(call: any, callback: any) {
    const { code, codeVerifier, redirectUri, clientId, resource } = call.request;
    if (!code || !codeVerifier) {
      recordExchangeFailure('missing_fields');
      return callback({ code: 3, message: 'code and code_verifier required' });
    }
    const codeHash = crypto.createHash('sha256').update(code).digest('hex');
    try {
      const result = await this.pool.query(
        `SELECT ac.client_id, ac.user_id, ac.redirect_uri, ac.code_challenge, ac.resource,
                ac.consumed_at, ac.expires_at, u.email, u.roles
         FROM identity.oauth_auth_codes ac
         JOIN identity.users u ON u.user_id = ac.user_id
         WHERE ac.code = $1`,
        [codeHash]
      );
      if (result.rows.length === 0) {
        recordExchangeFailure('unknown_code');
        return callback({ code: 16, message: 'invalid_grant' });
      }
      const row = result.rows[0];
      if (row.consumed_at !== null) {
        recordExchangeFailure('replay');
        return callback({ code: 16, message: 'invalid_grant' });
      }
      if (new Date(row.expires_at).getTime() <= Date.now()) {
        recordExchangeFailure('expired');
        return callback({ code: 16, message: 'invalid_grant' });
      }
      if (row.redirect_uri !== redirectUri || row.client_id !== clientId) {
        recordExchangeFailure('client_or_redirect_mismatch');
        return callback({ code: 16, message: 'invalid_grant' });
      }
      // PKCE S256: base64url(sha256(code_verifier)) === stored code_challenge
      const challenge = crypto.createHash('sha256').update(codeVerifier).digest('base64url');
      if (challenge !== row.code_challenge) {
        recordExchangeFailure('pkce_mismatch');
        return callback({ code: 16, message: 'invalid_grant' });
      }
      const audience = resource || row.resource || '';
      const { accessToken, expiresIn } = this.mintAccessToken(
        row.user_id, row.email, row.roles ?? [], audience,
      );
      const refreshToken = await this.redeemAuthCode(codeHash, row.user_id, clientId);
      if (refreshToken === null) {
        recordExchangeFailure('redeem_race');
        return callback({ code: 16, message: 'invalid_grant' });
      }
      log.info('OAuth code exchanged', { clientId, userId: row.user_id });
      callback(null, { accessToken, tokenType: 'Bearer', expiresIn, refreshToken });
    } catch (err: any) {
      recordExchangeFailure('internal');
      log.error('exchangeAuthCode failed', { error: err.message });
      callback({ code: 13, message: err.message });
    }
  }

  /**
   * RefreshOAuthToken — rotate the refresh token (revoke old, insert new) and mint a fresh
   * audience-bound access JWT.
   */
  async refreshOAuthToken(call: any, callback: any) {
    const { refreshToken, resource } = call.request;
    if (!refreshToken) return callback({ code: 3, message: 'refresh_token required' });
    const tokenHash = crypto.createHash('sha256').update(refreshToken).digest('hex');
    try {
      // last_used_at is bumped only on rotation ("last refreshed"), never per-request access.
      const rotated = await this.rotateRefreshToken(tokenHash, true);
      if (!rotated) {
        recordRefreshRejection('oauth');
        return callback({ code: 16, message: 'invalid_grant' });
      }
      const { user_id, email, roles } = rotated.row;
      const newRefreshToken = rotated.refreshToken;
      const { accessToken, expiresIn } = this.mintAccessToken(
        user_id, email, roles ?? [], resource || '',
      );
      log.info('OAuth token refreshed', { userId: user_id });
      callback(null, { accessToken, tokenType: 'Bearer', expiresIn, refreshToken: newRefreshToken });
    } catch (err: any) {
      log.error('refreshOAuthToken failed', { error: err.message });
      callback({ code: 13, message: err.message });
    }
  }

  // ── Authorized-apps management ──────────────────────────────

  /**
   * ListAuthorizedApps — the calling user's active OAuth grants (per-user scoped). Returns only
   * non-sensitive metadata — never token hashes or secrets.
   */
  async listAuthorizedApps(call: any, callback: any) {
    const { userId } = call.request;
    if (!userId) return callback({ code: 3, message: 'userId required' });
    try {
      const result = await this.pool.query(
        `SELECT rt.client_id,
                oc.client_name,
                oc.redirect_uris,
                MIN(rt.created_at)   AS authorized_at,
                MAX(rt.last_used_at) AS last_used_at
         FROM identity.refresh_tokens rt
         JOIN identity.oauth_clients oc ON oc.client_id = rt.client_id
         WHERE rt.user_id = $1
           AND rt.client_id IS NOT NULL
           AND rt.revoked_at IS NULL
           AND rt.expires_at > NOW()
         GROUP BY rt.client_id, oc.client_name, oc.redirect_uris`,
        [userId]
      );
      callback(null, {
        apps: result.rows.map(r => ({
          clientId: r.client_id,
          clientName: r.client_name ?? r.client_id,
          authorizedAt: new Date(r.authorized_at),
          lastUsedAt: r.last_used_at ? new Date(r.last_used_at) : undefined,
          redirectUris: r.redirect_uris ?? [],
        })),
      });
    } catch (err: any) {
      log.error('listAuthorizedApps failed', { error: err.message });
      callback({ code: 13, message: err.message });
    }
  }

  /**
   * RevokeAuthorizedApp — revoke the calling user's refresh tokens for one OAuth client (access
   * JWTs expire naturally). Scoped by BOTH user_id AND client_id (IDOR-safe).
   */
  async revokeAuthorizedApp(call: any, callback: any) {
    const { userId, clientId } = call.request;
    if (!userId || !clientId) {
      return callback({ code: 3, message: 'userId and clientId required' });
    }
    try {
      await this.pool.query(
        `UPDATE identity.refresh_tokens SET revoked_at = NOW()
         WHERE user_id = $1 AND client_id = $2 AND revoked_at IS NULL`,
        [userId, clientId]
      );
      log.info('Authorized app revoked', { userId, clientId });
      callback(null, { success: true });
    } catch (err: any) {
      log.error('revokeAuthorizedApp failed', { error: err.message });
      callback({ code: 13, message: err.message });
    }
  }

  /**
   * GetUserMetadata — return the calling user's own profile metadata. Caller derived from the
   * x-user-id metadata header, not the request body (C-03).
   */
  async getUserMetadata(call: any, callback: any) {
    if (!call.metadata?.get) {
      return callback({ code: 13, message: 'missing metadata' });
    }
    const userId = userIdFrom(call.metadata);
    if (!userId) return callback({ code: 3, message: 'x-user-id header required' });
    try {
      const rows = await selectUserMetadata(this.pool, userId);
      if (rows.length === 0) {
        return callback({ code: 5, message: 'user not found' });
      }
      callback(null, { userMetadata: rowToUserMetadata(rows[0]) });
    } catch (err: any) {
      log.error('getUserMetadata failed', { error: err.message });
      callback(mapDbError(err));
    }
  }

  /**
   * UpdateUserMetadata — partial-update the calling user's own profile metadata. Caller derived
   * from the x-user-id metadata header, not the request body (C-03).
   */
  async updateUserMetadata(call: any, callback: any) {
    if (!call.metadata?.get) {
      return callback({ code: 13, message: 'missing metadata' });
    }
    const userId = userIdFrom(call.metadata);
    if (!userId) return callback({ code: 3, message: 'x-user-id header required' });
    const { sets, params } = buildMetadataSet(call.request);
    if (sets.length === 0) {
      return callback({ code: 3, message: 'at least one field required' });
    }
    sets.push(`metadata_updated_at = NOW()`);
    params.push(userId);
    try {
      const result = await this.pool.query(
        `UPDATE identity.users SET ${sets.join(', ')} WHERE user_id = $${params.length}
         RETURNING ${METADATA_COLUMNS}`,
        params,
      );
      if (result.rows.length === 0) {
        return callback({ code: 5, message: 'user not found' });
      }
      callback(null, { userMetadata: rowToUserMetadata(result.rows[0]) });
    } catch (err: any) {
      log.error('updateUserMetadata failed', { error: err.message });
      callback(mapDbError(err));
    }
  }

  /**
   * AdminGetUserMetadata — read ANY user's profile metadata (feature 183). Target selected by the
   * request-body user_id (never x-user-id). ADMIN-gated; no audit on read (like getUser/listUsers).
   */
  async adminGetUserMetadata(call: any, callback: any) {
    if (!this.adminGate(call, callback)) return;
    const userId = call.request.userId;
    if (!userId) return callback({ code: 3, message: 'user_id required' });
    try {
      const rows = await selectUserMetadata(this.pool, userId);
      if (rows.length === 0) return callback({ code: 5, message: 'user not found' });
      callback(null, { userMetadata: rowToUserMetadata(rows[0]) });
    } catch (err: any) {
      log.error('adminGetUserMetadata failed', { error: err.message });
      callback(mapDbError(err));
    }
  }

  /**
   * AdminUpdateUserMetadata — partial-update ANY user's profile metadata (feature 183). Target from
   * request-body user_id. ADMIN-gated; emits a best-effort ledger audit (acting admin + target,
   * no metadata values / no secrets).
   */
  async adminUpdateUserMetadata(call: any, callback: any) {
    if (!this.adminGate(call, callback)) return;
    const userId = call.request.userId;
    if (!userId) return callback({ code: 3, message: 'user_id required' });
    const { sets, params } = buildMetadataSet(call.request);
    if (sets.length === 0) {
      return callback({ code: 3, message: 'at least one field required' });
    }
    sets.push(`metadata_updated_at = NOW()`);
    params.push(userId);
    try {
      const result = await this.pool.query(
        `UPDATE identity.users SET ${sets.join(', ')} WHERE user_id = $${params.length}
         RETURNING ${METADATA_COLUMNS}`,
        params,
      );
      if (result.rows.length === 0) return callback({ code: 5, message: 'user not found' });
      const updatedFields = ['phone', 'displayName', 'metadata'].filter(
        (k) => call.request[k] !== undefined,
      );
      await this.auditSafe('identity.user.metadata_updated', userId, call.metadata, {
        acting_admin_user_id: userIdFrom(call.metadata),
        target_user_id: userId,
        updated_fields: updatedFields,
      });
      callback(null, { userMetadata: rowToUserMetadata(result.rows[0]) });
    } catch (err: any) {
      log.error('adminUpdateUserMetadata failed', { error: err.message });
      callback(mapDbError(err));
    }
  }

  // ── User management (admin-gated) ────────────────────────────
  // Every RPC below (reads included) requires the ADMIN access-scope bit; passwords are
  // write-only (never returned); audit emits are best-effort after commit, never rolled back.

  /**
   * Best-effort audit emit: swallows every error so a ledger outage never fails the mutation.
   * Double-guards the LedgerAudit contract (which also swallows internally).
   */
  private async auditSafe(
    eventType: string,
    targetUserId: string,
    metadata: any,
    payload: Record<string, unknown>,
  ): Promise<void> {
    try {
      await this.audit.append(eventType, targetUserId, metadata, payload);
    } catch (err: any) {
      log.error('audit emit failed (best-effort)', { eventType, error: err?.message });
    }
  }

  /** Guard shared by all eight admin RPCs: metadata present + ADMIN bit. Returns false + calls back on denial. */
  private adminGate(call: any, callback: any): boolean {
    if (!call.metadata?.get) {
      callback({ code: 13, message: 'missing metadata' });
      return false;
    }
    if (!hasAdminAccessScope(call.metadata)) {
      callback(ADMIN_SCOPE_ERROR);
      return false;
    }
    return true;
  }

  async createUser(call: any, callback: any) {
    if (!this.adminGate(call, callback)) return;
    const { email, password } = call.request;
    if (!email || !password) return callback({ code: 3, message: 'email and password required' });
    const roles = rolesToStrings(call.request.roles);
    const roleStrings = roles.length > 0 ? roles : ['trader'];
    try {
      const hash = await bcrypt.hash(password, 10);
      const result = await this.pool.query(
        `INSERT INTO identity.users (email, password_hash, roles)
         VALUES ($1, $2, $3)
         RETURNING user_id, email, roles, is_active, created_at`,
        [email, hash, roleStrings],
      );
      const row = result.rows[0];
      await this.auditSafe('identity.user.created', row.user_id, call.metadata, {
        acting_admin_user_id: userIdFrom(call.metadata),
        target_user_id: row.user_id,
        target_email: row.email,
      });
      callback(null, { user: toUserView(row) });
    } catch (err: any) {
      const mapped = mapDbError(err);
      if (mapped.code === 13) log.error('createUser failed', { error: err.message });
      callback(mapped);
    }
  }

  async listUsers(call: any, callback: any) {
    if (!this.adminGate(call, callback)) return;
    try {
      const result = await this.pool.query(
        `SELECT user_id, email, roles, is_active, created_at FROM identity.users ORDER BY created_at`,
      );
      callback(null, { users: result.rows.map(toUserView) });
    } catch (err: any) {
      log.error('listUsers failed', { error: err.message });
      callback({ code: 13, message: err.message });
    }
  }

  async getUser(call: any, callback: any) {
    if (!this.adminGate(call, callback)) return;
    const userId = call.request.userId;
    if (!userId) return callback({ code: 3, message: 'user_id required' });
    try {
      const result = await this.pool.query(
        `SELECT user_id, email, roles, is_active, created_at FROM identity.users WHERE user_id = $1`,
        [userId],
      );
      if (result.rows.length === 0) return callback({ code: 5, message: 'user not found' });
      callback(null, { user: toUserView(result.rows[0]) });
    } catch (err: any) {
      log.error('getUser failed', { error: err.message });
      callback({ code: 13, message: err.message });
    }
  }

  async updatePassword(call: any, callback: any) {
    if (!this.adminGate(call, callback)) return;
    const { userId, newPassword } = call.request;
    if (!userId || !newPassword) {
      return callback({ code: 3, message: 'user_id and new_password required' });
    }
    try {
      const hash = await bcrypt.hash(newPassword, 10);
      const result = await this.pool.query(
        `UPDATE identity.users SET password_hash = $1, updated_at = NOW() WHERE user_id = $2 RETURNING email`,
        [hash, userId],
      );
      if (result.rowCount === 0) return callback({ code: 5, message: 'user not found' });
      // Revoke the target's refresh tokens so a reset forces re-login, keyed on target user_id.
      await this.pool.query(
        `UPDATE identity.refresh_tokens SET revoked_at = NOW() WHERE user_id = $1 AND revoked_at IS NULL`,
        [userId],
      );
      await this.auditSafe('identity.user.password_updated', userId, call.metadata, {
        acting_admin_user_id: userIdFrom(call.metadata),
        target_user_id: userId,
        target_email: result.rows[0]?.email,
      });
      callback(null, {}); // empty — no password/hash echoed
    } catch (err: any) {
      log.error('updatePassword failed', { error: err.message });
      callback({ code: 13, message: err.message });
    }
  }

  async setUserRoles(call: any, callback: any) {
    if (!this.adminGate(call, callback)) return;
    const userId = call.request.userId;
    if (!userId) return callback({ code: 3, message: 'user_id required' });
    const roleStrings = rolesToStrings(call.request.roles);
    const newRolesHaveAdmin = roleStrings.includes('admin');
    try {
      // Atomic last-admin guard: the UPDATE only strips admin when the target is not the final
      // active admin — no count-then-write TOCTOU.
      const result = await this.pool.query(
        `UPDATE identity.users SET roles = $2::text[], updated_at = NOW()
           WHERE user_id = $1
             AND (
               $3 = true
               OR NOT ('admin' = ANY(roles))
               OR EXISTS (SELECT 1 FROM identity.users
                          WHERE user_id <> $1 AND is_active = true AND 'admin' = ANY(roles))
             )
         RETURNING user_id, email, roles, is_active, created_at`,
        [userId, roleStrings, newRolesHaveAdmin],
      );
      if (result.rowCount === 0) {
        const exists = await this.pool.query(
          `SELECT 1 FROM identity.users WHERE user_id = $1`,
          [userId],
        );
        if (exists.rowCount === 0) return callback({ code: 5, message: 'user not found' });
        return callback({ code: 9, message: 'cannot remove last admin' });
      }
      const row = result.rows[0];
      await this.auditSafe('identity.user.roles_updated', userId, call.metadata, {
        acting_admin_user_id: userIdFrom(call.metadata),
        target_user_id: userId,
        target_email: row.email,
        roles: roleStrings,
      });
      callback(null, { user: toUserView(row) });
    } catch (err: any) {
      log.error('setUserRoles failed', { error: err.message });
      callback({ code: 13, message: err.message });
    }
  }

  async setUserActive(call: any, callback: any) {
    if (!this.adminGate(call, callback)) return;
    const userId = call.request.userId;
    const active = Boolean(call.request.active);
    if (!userId) return callback({ code: 3, message: 'user_id required' });
    try {
      // For active=false, the same atomic last-admin guard: only deactivate when the target is not
      // the final active admin. active=true is unguarded.
      const result = await this.pool.query(
        `UPDATE identity.users SET is_active = $2, updated_at = NOW()
           WHERE user_id = $1
             AND (
               $2 = true
               OR NOT ('admin' = ANY(roles))
               OR EXISTS (SELECT 1 FROM identity.users
                          WHERE user_id <> $1 AND is_active = true AND 'admin' = ANY(roles))
             )
         RETURNING user_id, email, roles, is_active, created_at`,
        [userId, active],
      );
      if (result.rowCount === 0) {
        const exists = await this.pool.query(
          `SELECT 1 FROM identity.users WHERE user_id = $1`,
          [userId],
        );
        if (exists.rowCount === 0) return callback({ code: 5, message: 'user not found' });
        return callback({ code: 9, message: 'cannot remove last admin' });
      }
      if (!active) {
        // Revoke the deactivated user's refresh tokens.
        await this.pool.query(
          `UPDATE identity.refresh_tokens SET revoked_at = NOW() WHERE user_id = $1 AND revoked_at IS NULL`,
          [userId],
        );
      }
      const row = result.rows[0];
      await this.auditSafe(
        active ? 'identity.user.activated' : 'identity.user.deactivated',
        userId,
        call.metadata,
        {
          acting_admin_user_id: userIdFrom(call.metadata),
          target_user_id: userId,
          target_email: row.email,
          active,
        },
      );
      callback(null, { user: toUserView(row) });
    } catch (err: any) {
      log.error('setUserActive failed', { error: err.message });
      callback({ code: 13, message: err.message });
    }
  }

  async listAdminUserIds(call: any, callback: any) {
    return listAdminUserIds(this.pool, call, callback);
  }

  // SAN gate shared by the four external-identity RPCs: runs before any header or pool access.
  private peerGate(rpc: ExternalIdentityRpc, call: any, callback: any): boolean {
    if (hasPeerSan(call, EXTERNAL_IDENTITY_PEER_SANS[rpc])) return true;
    callback(peerDenied(rpc));
    return false;
  }

  // SSO sessions exist only when an issuer is in play; `local` refuses like LinkExternalIdentity does.
  private ssoDisabled(callback: any): boolean {
    if (readAuthMode(this.config) !== 'local') return false;
    callback({ code: 9, message: 'sso disabled' });
    return true;
  }

  async resolveExternalIdentity(call: any, callback: any) {
    if (!this.peerGate('ResolveExternalIdentity', call, callback)) return;
    const { issuer, subject } = call.request;
    if (!issuer || !subject) return callback({ code: 3, message: 'issuer and subject required' });
    if (this.ssoDisabled(callback)) return;
    try {
      const r = await this.pool.query(
        `SELECT u.user_id, u.roles, u.is_active FROM identity.external_identities e
         JOIN identity.users u USING (user_id) WHERE e.issuer = $1 AND e.subject = $2`,
        [issuer, subject]
      );
      if (r.rows.length === 0) return callback({ code: 9, message: 'not linked' });
      const row = r.rows[0];
      if (!row.is_active) return callback({ code: 9, message: 'account inactive' });
      callback(null, { userId: row.user_id, roles: stringsToRoles(row.roles), isActive: true });
    } catch (err: any) {
      log.error('resolveExternalIdentity failed', { error: err?.message });
      callback({ code: 13, message: 'resolve failed' });
    }
  }

  async issueSessionForUser(call: any, callback: any) {
    if (!this.peerGate('IssueSessionForUser', call, callback)) return;
    const { userId } = call.request;
    if (!userId) return callback({ code: 3, message: 'userId required' });
    if (this.ssoDisabled(callback)) return;
    try {
      const r = await this.pool.query(
        'SELECT user_id, email, roles, is_active FROM identity.users WHERE user_id = $1',
        [userId]
      );
      if (r.rows.length === 0) return callback({ code: 5, message: 'user not found' });
      const user = r.rows[0];
      if (!user.is_active) return callback({ code: 9, message: 'account inactive' });
      const minted = this.mintAccessToken(user.user_id, user.email, user.roles);
      const refreshToken = await this.issueRefreshToken(user.user_id);
      callback(
        null,
        sessionResponse(minted, refreshToken, { userId: user.user_id, email: user.email, roles: user.roles }),
      );
    } catch (err: any) {
      log.error('issueSessionForUser failed', { error: err?.message });
      callback({ code: 13, message: 'session issue failed' });
    }
  }

  async linkExternalIdentity(call: any, callback: any) {
    if (!this.peerGate('LinkExternalIdentity', call, callback)) return;
    const { userId, issuer, subject, password } = call.request;
    if (!userId || !issuer || !subject || !password) {
      return callback({ code: 3, message: 'userId, issuer, subject and password required' });
    }
    if (readAuthMode(this.config) !== 'both') {
      recordLinkFailure('link_disabled');
      return callback({ code: 9, message: 'link disabled' });
    }
    try {
      const check = await this.verifyPassword({ userId }, password);
      if (!('user' in check)) {
        if (check.reason === 'inactive') {
          recordLinkFailure('inactive');
          return callback({ code: 9, message: 'account inactive' });
        }
        recordLinkFailure('invalid_credentials');
        return callback({ code: 9, message: 'invalid credentials' });
      }
      const refusal = await this.insertLink(issuer, subject, userId);
      if (refusal) {
        recordLinkFailure(refusal === 'account already linked' ? 'already_linked' : 'already_linked_issuer');
        return callback({ code: 9, message: refusal });
      }
      callback(null, {});
      void this.auditSafe('identity.external.linked', userId, call.metadata, {
        user_id: userId,
        issuer,
        outcome: 'linked',
      });
    } catch (err: any) {
      recordLinkFailure('internal');
      log.error('linkExternalIdentity failed', { error: err?.message });
      callback({ code: 13, message: 'link failed' });
    }
  }

  // Returns a refusal message, or null once the row is inserted; a unique violation is mapped by
  // constraint name before mapDbError ever sees it (D-118).
  private async insertLink(
    issuer: string,
    subject: string,
    userId: string,
    retried = false,
  ): Promise<string | null> {
    try {
      await this.pool.query(
        'INSERT INTO identity.external_identities (issuer, subject, user_id) VALUES ($1, $2, $3)',
        [issuer, subject, userId]
      );
      return null;
    } catch (err: any) {
      if (err?.code !== '23505') throw err;
      if (err.constraint === EXTERNAL_IDENTITIES_ISSUER_USER_KEY) return 'already linked to this issuer';
      if (err.constraint !== EXTERNAL_IDENTITIES_PKEY) throw err;
      const owner = await this.pool.query(
        'SELECT user_id FROM identity.external_identities WHERE issuer = $1 AND subject = $2',
        [issuer, subject]
      );
      if (owner.rows.length === 0) {
        if (retried) throw err;
        return this.insertLink(issuer, subject, userId, true);
      }
      return owner.rows[0].user_id === userId ? 'already linked to this issuer' : 'account already linked';
    }
  }

  async getExternalIdentityLinks(call: any, callback: any) {
    if (!this.peerGate('GetExternalIdentityLinks', call, callback)) return;
    const { userId } = call.request;
    if (!userId) return callback({ code: 3, message: 'userId required' });
    try {
      const r = await this.pool.query(
        'SELECT issuer FROM identity.external_identities WHERE user_id = $1 ORDER BY issuer',
        [userId]
      );
      callback(null, { issuers: r.rows.map((row: any) => row.issuer) });
    } catch (err: any) {
      log.error('getExternalIdentityLinks failed', { error: err?.message });
      callback({ code: 13, message: 'link lookup failed' });
    }
  }
}
