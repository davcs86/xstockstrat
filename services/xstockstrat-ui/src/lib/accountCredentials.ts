import { BrokerType } from '@xstockstrat/proto/common/v1/common_pb';

/** What the broker-account forms collect; a broker reads only its own fields. */
export interface CredentialState {
  apiKey: string;
  apiSecret: string;
  consumerKey: string;
  accessToken: string;
  accessTokenSecret: string;
  ibkrAccountId: string;
  signatureKey: string;
  encryptionKey: string;
  dhPrime: string;
}

export const EMPTY_CREDENTIALS: CredentialState = {
  apiKey: '',
  apiSecret: '',
  consumerKey: '',
  accessToken: '',
  accessTokenSecret: '',
  ibkrAccountId: '',
  signatureKey: '',
  encryptionKey: '',
  dhPrime: '',
};

export type CredentialInput = {
  field: keyof CredentialState;
  label: string;
  /** `pem` is multiline: a one-line input would drop its newlines. */
  kind: 'secret' | 'text' | 'pem';
};

const ALPACA_INPUTS: CredentialInput[] = [
  { field: 'apiKey', label: 'API Key', kind: 'secret' },
  { field: 'apiSecret', label: 'API Secret', kind: 'secret' },
];

const IBKR_INPUTS: CredentialInput[] = [
  { field: 'consumerKey', label: 'Consumer Key', kind: 'secret' },
  { field: 'accessToken', label: 'Access Token', kind: 'secret' },
  { field: 'accessTokenSecret', label: 'Access Token Secret', kind: 'secret' },
  { field: 'ibkrAccountId', label: 'IBKR Account ID', kind: 'text' },
  { field: 'signatureKey', label: 'Signature key (PEM)', kind: 'pem' },
  { field: 'encryptionKey', label: 'Encryption key (PEM)', kind: 'pem' },
  { field: 'dhPrime', label: 'DH prime (PEM)', kind: 'pem' },
];

/** The inputs a broker's credentials need, in form order. An offline account has none. */
export function credentialInputs(brokerType: BrokerType): CredentialInput[] {
  if (brokerType === BrokerType.OFFLINE) return [];
  return brokerType === BrokerType.IBKR ? IBKR_INPUTS : ALPACA_INPUTS;
}

export const CREDENTIAL_REQUIRED = 'This field is required';

/** The message of each of the broker's fields left empty; empty when the form may be sent. */
export function credentialErrors(
  brokerType: BrokerType,
  creds: CredentialState,
): Partial<Record<keyof CredentialState, string>> {
  return Object.fromEntries(
    credentialInputs(brokerType)
      .filter(({ field }) => creds[field] === '')
      .map(({ field }) => [field, CREDENTIAL_REQUIRED]),
  );
}

/** The `credentials_json` blob the trading service reads for this broker; empty for an offline account. */
export function buildCredentialsJson(brokerType: BrokerType, creds: CredentialState): string {
  if (brokerType === BrokerType.OFFLINE) return '';
  return brokerType === BrokerType.IBKR
    ? JSON.stringify({
        consumer_key: creds.consumerKey,
        access_token: creds.accessToken,
        access_token_secret: creds.accessTokenSecret,
        ibkr_account_id: creds.ibkrAccountId,
        signature_key: creds.signatureKey,
        encryption_key: creds.encryptionKey,
        dh_prime: creds.dhPrime,
      })
    : JSON.stringify({ api_key: creds.apiKey, api_secret: creds.apiSecret });
}
