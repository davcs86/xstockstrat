/**
 * Canonical BrokerAccount fixtures.
 *
 * Shape source: `xstockstrat.trading.v1.BrokerAccount`
 * (packages/proto/trading/v1/trading.proto). Field names are the Connect-JSON
 * camelCase proto names, so the same object works both as a gRPC handler
 * response init (mock-backend.ts) and as a page.route() fulfill body.
 *
 * Registered in e2e/fixtures/INVENTORY.md — update it when this file changes.
 */

/** CREDENTIAL_STATUS_VALID */
const CREDENTIAL_STATUS_VALID = 1;

export const BROKER_ACCOUNT_ALPACA = {
  id: 'alpaca-default',
  displayName: 'Alpaca Paper',
  brokerType: 1, // BROKER_TYPE_ALPACA
  isPaper: true,
  isActive: true,
  credentialStatus: CREDENTIAL_STATUS_VALID,
};

export const BROKER_ACCOUNT_IBKR = {
  id: 'ibkr-001',
  displayName: 'IBKR Paper',
  brokerType: 2, // BROKER_TYPE_IBKR
  isPaper: true,
  isActive: true,
  credentialStatus: CREDENTIAL_STATUS_VALID,
};

/**
 * IBKR credential-form inputs (feature 249), keyed by the form's CredentialState names. The
 * PEM-shaped values are deliberately not keys (no "PRIVATE KEY" header) so no gitleaks rule fires.
 */
export const IBKR_TEST_CREDENTIALS_INPUT = {
  consumerKey: 'TESTCONSUMER',
  accessToken: 'test-access-token',
  accessTokenSecret: 'test-access-token-secret',
  ibkrAccountId: 'DU0000000',
  signatureKey: '-----BEGIN TEST-----\nnot-a-signature-key\n-----END TEST-----',
  encryptionKey: '-----BEGIN TEST-----\nnot-an-encryption-key\n-----END TEST-----',
  dhPrime: '-----BEGIN TEST-----\nnot-a-dh-prime\n-----END TEST-----',
};

/** Response to a successful RegisterBrokerAccount in registration flows. */
export const BROKER_ACCOUNT_NEW = {
  id: 'new-account-001',
  displayName: 'New Account',
  brokerType: 1,
  isPaper: true,
  isActive: true,
  credentialStatus: CREDENTIAL_STATUS_VALID,
};

/** CREDENTIAL_STATUS_UNSPECIFIED — offline accounts have no credentials to validate. */
const CREDENTIAL_STATUS_UNSPECIFIED = 0;

/** An offline (manually-tracked) account (feature 157): broker_type OFFLINE, no credentials. */
export const BROKER_ACCOUNT_OFFLINE = {
  id: 'offline-001',
  displayName: 'Offline Book',
  brokerType: 3, // BROKER_TYPE_OFFLINE
  isPaper: true,
  isActive: true,
  credentialStatus: CREDENTIAL_STATUS_UNSPECIFIED,
};

/**
 * A halted broker account (feature 179). `isActive: true` AND `halted: true` together — the
 * load-bearing invariant: the Resume action lives inside the `isActive` gate, so a halted-but-
 * inactive fixture would make Step 8 green vacuously (fails.md:1650). `haltSource: 1` =
 * HALT_SOURCE_BRACKET_PROTECTION.
 */
export const BROKER_ACCOUNT_HALTED = {
  id: 'halted-001',
  displayName: 'Halted Alpaca',
  brokerType: 1, // BROKER_TYPE_ALPACA
  isPaper: true,
  isActive: true,
  credentialStatus: CREDENTIAL_STATUS_VALID,
  halted: true,
  haltReason: 'bracket flatten failed',
  haltSource: 1, // HALT_SOURCE_BRACKET_PROTECTION
};

/** A real-money Alpaca account (feature 390). Not in BROKER_ACCOUNTS. */
export const BROKER_ACCOUNT_LIVE = {
  ...BROKER_ACCOUNT_ALPACA,
  id: 'alpaca-live-001',
  displayName: 'Alpaca live',
  isPaper: false,
};

export const BROKER_ACCOUNT_LIVE_HALTED = {
  ...BROKER_ACCOUNT_HALTED,
  id: 'halted-live-001',
  displayName: 'Halted live',
  isPaper: false,
};

/** A deregistered live account: still listed, so it may be the selected one. */
export const BROKER_ACCOUNT_LIVE_INACTIVE = {
  ...BROKER_ACCOUNT_LIVE,
  id: 'alpaca-live-old',
  displayName: 'Old live',
  isActive: false,
};

/** An offline account whose records are of real money. */
export const BROKER_ACCOUNT_OFFLINE_LIVE = {
  ...BROKER_ACCOUNT_OFFLINE,
  id: 'offline-live-001',
  displayName: 'Schwab manual',
  isPaper: false,
};

/** Blocked because its broker cannot be reached; not halted, so there is nothing to resume. */
export const BROKER_ACCOUNT_UNREACHABLE = { ...BROKER_ACCOUNT_ALPACA, brokerUnreachable: true };

/** The default two-account universe (Alpaca + IBKR paper). */
export const BROKER_ACCOUNTS = [BROKER_ACCOUNT_ALPACA, BROKER_ACCOUNT_IBKR];
