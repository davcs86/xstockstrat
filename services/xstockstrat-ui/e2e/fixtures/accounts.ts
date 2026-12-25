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

/**
 * Feature 390 — paper or live is a property of each account. A live Alpaca account: its orders
 * reach a real broker, so the ticket and the edit sheet ask for a confirmation.
 */
export const BROKER_ACCOUNT_ALPACA_LIVE = {
  id: 'alpaca-live-001',
  displayName: 'Alpaca live',
  brokerType: 1, // BROKER_TYPE_ALPACA
  isPaper: false,
  isActive: true,
  credentialStatus: CREDENTIAL_STATUS_VALID,
};

/** A live offline account (feature 390): live, but its orders never reach a broker. */
export const BROKER_ACCOUNT_OFFLINE_LIVE = {
  id: 'offline-live-001',
  displayName: 'Schwab manual',
  brokerType: 3, // BROKER_TYPE_OFFLINE
  isPaper: false,
  isActive: true,
  credentialStatus: CREDENTIAL_STATUS_UNSPECIFIED,
};

/** A live account that is also halted (feature 390, @AC-93): `isActive` and `halted` together. */
export const BROKER_ACCOUNT_HALTED_LIVE = {
  ...BROKER_ACCOUNT_HALTED,
  id: 'halted-live-001',
  displayName: 'Halted live',
  isPaper: false,
};

/** `BROKER_ACCOUNT_ALPACA` blocked because its broker cannot be read (feature 390); not halted. */
export const BROKER_ACCOUNT_UNREACHABLE = {
  ...BROKER_ACCOUNT_ALPACA,
  brokerUnreachable: true,
};

/** A deregistered live account (feature 390): listed, but never the /insights default mode. */
export const BROKER_ACCOUNT_LIVE_INACTIVE = {
  ...BROKER_ACCOUNT_ALPACA_LIVE,
  id: 'old-live-001',
  displayName: 'Old live',
  isActive: false,
};

/** A deregistered paper account (feature 390, @AC-139): still listed, no longer active. */
export const BROKER_ACCOUNT_INACTIVE = {
  id: 'old-paper-001',
  displayName: 'Old paper',
  brokerType: 1, // BROKER_TYPE_ALPACA
  isPaper: true,
  isActive: false,
  credentialStatus: CREDENTIAL_STATUS_VALID,
};

/** An account id no accounts list contains (feature 390, @AC-92, @AC-123). */
export const UNLISTED_ACCOUNT_ID = 'acct-gone';

/** `GetTradingEnvironment` bodies (feature 390): the deployment's live switch on and off. */
export const TRADING_ENVIRONMENT_LIVE_ON = { liveTradingEnabled: true, applicationEnv: 'staging' };
export const TRADING_ENVIRONMENT_LIVE_OFF = {
  liveTradingEnabled: false,
  applicationEnv: 'staging',
};

/** The default two-account universe (Alpaca + IBKR paper). */
export const BROKER_ACCOUNTS = [BROKER_ACCOUNT_ALPACA, BROKER_ACCOUNT_IBKR];
