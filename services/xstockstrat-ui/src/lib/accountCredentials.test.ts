import { describe, expect, it } from 'vitest';
import { BrokerType } from '@xstockstrat/proto/common/v1/common_pb';
import {
  CREDENTIAL_REQUIRED,
  EMPTY_CREDENTIALS,
  buildCredentialsJson,
  credentialErrors,
  credentialInputs,
} from './accountCredentials';

const PEM = '-----BEGIN TEST-----\nline\n-----END TEST-----';
const FILLED = {
  apiKey: 'k',
  apiSecret: 's',
  consumerKey: 'ck',
  accessToken: 'at',
  accessTokenSecret: 'ats',
  ibkrAccountId: 'DU1',
  signatureKey: PEM,
  encryptionKey: PEM,
  dhPrime: PEM,
};

describe('credentialInputs', () => {
  it('asks Alpaca for its key and secret, both hidden', () => {
    expect(credentialInputs(BrokerType.ALPACA)).toEqual([
      { field: 'apiKey', label: 'API Key', kind: 'secret' },
      { field: 'apiSecret', label: 'API Secret', kind: 'secret' },
    ]);
  });

  it('asks IBKR for all seven values, the three key files multiline', () => {
    const inputs = credentialInputs(BrokerType.IBKR);
    expect(inputs.map((i) => i.field)).toEqual([
      'consumerKey',
      'accessToken',
      'accessTokenSecret',
      'ibkrAccountId',
      'signatureKey',
      'encryptionKey',
      'dhPrime',
    ]);
    expect(inputs.filter((i) => i.kind === 'pem').map((i) => i.field)).toEqual([
      'signatureKey',
      'encryptionKey',
      'dhPrime',
    ]);
  });

  it('asks an offline account for nothing', () => {
    expect(credentialInputs(BrokerType.OFFLINE)).toEqual([]);
  });
});

describe('credentialErrors', () => {
  it('names every empty field of the broker, and no other broker’s', () => {
    expect(credentialErrors(BrokerType.ALPACA, EMPTY_CREDENTIALS)).toEqual({
      apiKey: CREDENTIAL_REQUIRED,
      apiSecret: CREDENTIAL_REQUIRED,
    });
    expect(credentialErrors(BrokerType.IBKR, { ...FILLED, encryptionKey: '' })).toEqual({
      encryptionKey: CREDENTIAL_REQUIRED,
    });
  });

  it('refuses nothing once the broker’s fields are filled', () => {
    expect(
      credentialErrors(BrokerType.ALPACA, { ...EMPTY_CREDENTIALS, apiKey: 'k', apiSecret: 's' }),
    ).toEqual({});
    expect(credentialErrors(BrokerType.IBKR, FILLED)).toEqual({});
  });

  it('never refuses an offline account', () => {
    expect(credentialErrors(BrokerType.OFFLINE, EMPTY_CREDENTIALS)).toEqual({});
  });
});

describe('buildCredentialsJson', () => {
  it('builds the Alpaca blob', () => {
    expect(JSON.parse(buildCredentialsJson(BrokerType.ALPACA, FILLED))).toEqual({
      api_key: 'k',
      api_secret: 's',
    });
  });

  it('builds the IBKR blob with its seven keys and the PEM newlines kept', () => {
    expect(JSON.parse(buildCredentialsJson(BrokerType.IBKR, FILLED))).toEqual({
      consumer_key: 'ck',
      access_token: 'at',
      access_token_secret: 'ats',
      ibkr_account_id: 'DU1',
      signature_key: PEM,
      encryption_key: PEM,
      dh_prime: PEM,
    });
  });

  it('registers an offline account with an empty blob', () => {
    expect(buildCredentialsJson(BrokerType.OFFLINE, FILLED)).toBe('');
  });
});
