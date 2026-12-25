'use client';

// Shared broker-account building blocks (credential helpers, row, add-account form) used by
// AccountsModule.

import React from 'react';
import { useForm, Controller, useWatch } from 'react-hook-form';
import { zodResolver } from '@hookform/resolvers/zod';
import { z } from 'zod';
import { useAccountContext } from '@/context/AccountContext';
import { tradingClient } from '@/lib/browserClients/tradingClient';
import { BrokerType } from '@xstockstrat/proto/common/v1/common_pb';
import { MODE_LABEL, accountMode, toPbTradingMode, type AccountMode } from '@/lib/tradingMode';
import type { BrokerAccount } from '@xstockstrat/proto/trading/v1/trading_pb';
import { Badge } from '../ui/badge';
import { Button } from '../ui/button';
import { Input } from '../ui/input';
import { Textarea } from '../ui/textarea';
import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from '../ui/select';
import { Field, FieldError } from '../ui/field';
import { ToggleGroup, ToggleGroupItem } from '../ui/toggle-group';
import { TradingModeBadge } from '../shared/TradingModeBadge';
import { BrokerUnreachableBadge } from './BrokerUnreachableBadge';
import { RowActionsMenu } from '../shared/RowActionsMenu';
import { FormDialog } from '../shared/FormDialog';
import { CredentialStatusBadge } from './CredentialStatusBadge';
import { HaltBadge } from './HaltBadge';
import { EnumBadge, HALT_SOURCE } from '@/lib/opportunityShared';
import { useIsAdmin } from '@/hooks/useLiveStrategies';
import { brokerLabel } from '@/lib/brokers';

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

const CREDENTIAL_KEYS = Object.keys(EMPTY_CREDENTIALS) as (keyof CredentialState)[];

/** Rebuilds CredentialState from a `useWatch({ name: CREDENTIAL_KEYS })` result (same order). */
function credsFromWatch(values: readonly (string | undefined)[]): CredentialState {
  return Object.fromEntries(
    CREDENTIAL_KEYS.map((key, i) => [key, values[i] ?? '']),
  ) as unknown as CredentialState;
}

/** Builds the broker-type-specific credentials_json blob from form state. */
export function buildCredentialsJson(brokerType: BrokerType, creds: CredentialState): string {
  // Offline accounts have no broker credentials — register with an empty blob.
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

// Shared broker-conditional credential schema (don't duplicate at call sites). Fields outside the
// given broker's branch stay unconstrained z.string() so the inferred type matches CredentialState.
export function credentialSchema(brokerType: BrokerType) {
  const requiredMsg = 'This field is required';
  // Offline accounts have no credentials — every field is unconstrained.
  if (brokerType === BrokerType.OFFLINE) {
    return z.object({
      apiKey: z.string(),
      apiSecret: z.string(),
      consumerKey: z.string(),
      accessToken: z.string(),
      accessTokenSecret: z.string(),
      ibkrAccountId: z.string(),
      signatureKey: z.string(),
      encryptionKey: z.string(),
      dhPrime: z.string(),
    });
  }
  return brokerType === BrokerType.IBKR
    ? z.object({
        apiKey: z.string(),
        apiSecret: z.string(),
        consumerKey: z.string().min(1, requiredMsg),
        accessToken: z.string().min(1, requiredMsg),
        accessTokenSecret: z.string().min(1, requiredMsg),
        ibkrAccountId: z.string().min(1, requiredMsg),
        signatureKey: z.string().min(1, requiredMsg),
        encryptionKey: z.string().min(1, requiredMsg),
        dhPrime: z.string().min(1, requiredMsg),
      })
    : z.object({
        apiKey: z.string().min(1, requiredMsg),
        apiSecret: z.string().min(1, requiredMsg),
        consumerKey: z.string(),
        accessToken: z.string(),
        accessTokenSecret: z.string(),
        ibkrAccountId: z.string(),
        signatureKey: z.string(),
        encryptionKey: z.string(),
        dhPrime: z.string(),
      });
}

type CredentialInput = {
  field: keyof CredentialState;
  placeholder: string;
  kind: 'secret' | 'text' | 'pem';
};

const IBKR_INPUTS: CredentialInput[] = [
  { field: 'consumerKey', placeholder: 'Consumer Key', kind: 'secret' },
  { field: 'accessToken', placeholder: 'Access Token', kind: 'secret' },
  { field: 'accessTokenSecret', placeholder: 'Access Token Secret', kind: 'secret' },
  { field: 'ibkrAccountId', placeholder: 'IBKR Account ID', kind: 'text' },
  // PEM is multiline — a password Input would drop the newlines.
  { field: 'signatureKey', placeholder: 'Signature key (PEM)', kind: 'pem' },
  { field: 'encryptionKey', placeholder: 'Encryption key (PEM)', kind: 'pem' },
  { field: 'dhPrime', placeholder: 'DH prime (PEM)', kind: 'pem' },
];

const ALPACA_INPUTS: CredentialInput[] = [
  { field: 'apiKey', placeholder: 'API Key', kind: 'secret' },
  { field: 'apiSecret', placeholder: 'API Secret', kind: 'secret' },
];

/** Broker-type-specific secret inputs, shared by the add and edit forms. */
export function CredentialFields({
  brokerType,
  creds,
  onChange,
  errors,
}: {
  brokerType: BrokerType;
  creds: CredentialState;
  onChange: (next: CredentialState) => void;
  errors?: Partial<Record<keyof CredentialState, { message?: string }>>;
}) {
  // Offline accounts have no credentials — render no secret inputs.
  if (brokerType === BrokerType.OFFLINE) {
    return null;
  }

  const inputs = brokerType === BrokerType.IBKR ? IBKR_INPUTS : ALPACA_INPUTS;
  return (
    <>
      {inputs.map(({ field, placeholder, kind }) => {
        const common = {
          placeholder,
          value: creds[field],
          onChange: (e: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement>) =>
            onChange({ ...creds, [field]: e.target.value }),
          required: true,
        };
        return (
          <Field key={field}>
            {kind === 'pem' ? (
              <Textarea {...common} autoComplete="off" spellCheck={false} rows={4} />
            ) : (
              <Input {...common} type={kind === 'secret' ? 'password' : undefined} />
            )}
            <FieldError errors={[errors?.[field]]} />
          </Field>
        );
      })}
    </>
  );
}

/** Inline form to replace the stored API secrets for an existing account. */
export function EditCredentialsForm({
  account,
  onDone,
}: {
  account: BrokerAccount;
  onDone: () => void;
}) {
  const { refreshAccounts } = useAccountContext();
  const [error, setError] = React.useState<string | null>(null);
  const {
    control,
    handleSubmit,
    setValue,
    reset,
    formState: { isSubmitting, errors },
  } = useForm<CredentialState>({
    // This consumer's broker is a fixed prop (not user-selectable), so a static credentialSchema
    // call is enough — no ref/watch indirection like AddAccountForm needs.
    resolver: zodResolver(credentialSchema(account.brokerType)),
    defaultValues: EMPTY_CREDENTIALS,
  });

  // Watched only to drive CredentialFields' controlled value — it stays react-hook-form-unaware.
  const creds = useWatch({ control, name: CREDENTIAL_KEYS });

  React.useEffect(() => () => reset(EMPTY_CREDENTIALS), [reset]);

  function handleCredsChange(next: CredentialState) {
    CREDENTIAL_KEYS.forEach((key) => setValue(key, next[key]));
  }

  async function onSubmit(values: CredentialState) {
    setError(null);
    try {
      await tradingClient.updateBrokerAccountCredentials({
        accountId: account.id,
        credentialsJson: buildCredentialsJson(account.brokerType, values),
      });
      reset(EMPTY_CREDENTIALS);
      await refreshAccounts();
      onDone();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to update credentials');
    }
  }

  return (
    <form onSubmit={handleSubmit(onSubmit)} className="space-y-3">
      <p className="text-xs text-muted-foreground">
        Enter new {brokerLabel(account.brokerType)} secrets to replace the stored ones. They are
        validated against the broker on save.
        {account.brokerType === BrokerType.IBKR &&
          " Rotating requires all seven values, including the three key files (signature key, encryption key and DH prime) from IBKR's OAuth self-service portal."}
      </p>
      <CredentialFields
        brokerType={account.brokerType}
        creds={credsFromWatch(creds)}
        onChange={handleCredsChange}
        errors={errors}
      />
      {error && <p className="text-xs text-destructive">{error}</p>}
      <div className="flex gap-1">
        <Button type="submit" size="sm" disabled={isSubmitting}>
          {isSubmitting ? 'Saving...' : 'Save keys'}
        </Button>
        <Button type="button" size="sm" variant="ghost" onClick={onDone} disabled={isSubmitting}>
          Cancel
        </Button>
      </div>
    </form>
  );
}

/**
 * One registered-account row: identity badges + edit-keys/remove actions + edit-credentials form.
 * Owns its confirm/edit/remove state; `className` tunes row padding per host.
 */
export function AccountRow({
  account,
  className = 'p-3',
  showId = false,
}: {
  account: BrokerAccount;
  className?: string;
  /** Show the account's UUID under its name (the full accounts page; off on the compact panel). */
  showId?: boolean;
}) {
  const {
    accounts,
    selectedAccountId,
    setSelectedAccountId,
    refreshAccounts,
    applyAccountUpdate,
    liveTradingEnabled,
    liveBlockedReason,
  } = useAccountContext();
  const isAdmin = useIsAdmin().data === true;
  const isLive = !account.isPaper;
  // Why this live account's write controls are off, or null. Remove is never blocked.
  const blockedReason = isLive ? liveBlockedReason : null;
  // Resume is refused only by the deployment switch, never by the role.
  const liveSwitchOff = isLive && liveTradingEnabled !== true;
  const [editing, setEditing] = React.useState(false);
  const [removing, setRemoving] = React.useState(false);
  const [resuming, setResuming] = React.useState(false);
  // Offline accounts have no credentials — hide "Edit keys" (the backend rejects the update for offline).
  const isOffline = account.brokerType === BrokerType.OFFLINE;

  async function handleRemove() {
    setRemoving(true);
    try {
      await tradingClient.deregisterBrokerAccount({ accountId: account.id });
      const remaining = accounts.find((a) => a.isActive && a.id !== account.id);
      await refreshAccounts();
      if (selectedAccountId === account.id) {
        setSelectedAccountId(remaining?.id ?? null);
      }
    } finally {
      setRemoving(false);
    }
  }

  async function handleResume() {
    setResuming(true);
    try {
      // Optimistic clear from the authoritative response, then a background refetch (feature 179).
      const { account: updated } = await tradingClient.resumeAccount({ accountId: account.id });
      if (updated) applyAccountUpdate(updated);
      await refreshAccounts();
    } finally {
      setResuming(false);
    }
  }

  return (
    <div
      data-testid={`account-row-${account.id}`}
      className={`rounded-md border ${className}${!account.isActive ? ' opacity-50' : ''}`}
    >
      <div className="flex items-center justify-between gap-2">
        <div className="min-w-0">
          <div className="flex flex-wrap items-center gap-x-1.5 gap-y-1">
            <span className="text-sm font-medium">{account.displayName}</span>
            <Badge variant="secondary">{brokerLabel(account.brokerType)}</Badge>
            <TradingModeBadge mode={accountMode(account)} className="" />
            <CredentialStatusBadge status={account.credentialStatus} />
            {account.brokerUnreachable === true && <BrokerUnreachableBadge />}
            {account.halted === true && (
              <>
                <HaltBadge reason={account.haltReason} />
                {account.haltReason && (
                  <span className="text-xs text-muted-foreground">{account.haltReason}</span>
                )}
                <EnumBadge render={HALT_SOURCE[account.haltSource]} />
              </>
            )}
            {showId && (
              <span className="font-mono text-[11px] break-all text-muted-foreground">
                {account.id}
              </span>
            )}
          </div>
        </div>
        {account.isActive && (
          <div className="shrink-0">
            <RowActionsMenu
              triggerLabel={`Actions for ${account.displayName}`}
              actions={[
                ...(isOffline
                  ? []
                  : [
                      {
                        label: 'Edit keys',
                        disabled: !!blockedReason,
                        onSelect: () => setEditing(true),
                      },
                    ]),
                ...(isAdmin && account.halted
                  ? [
                      {
                        label: 'Resume',
                        onSelect: handleResume,
                        disabled: resuming || liveSwitchOff,
                        confirm: {
                          title: 'Resume account',
                          description: (
                            <>
                              Resume {account.displayName}? Halt reason: {account.haltReason}. This
                              clears the halt and re-enables order placement.
                            </>
                          ),
                        },
                      },
                    ]
                  : []),
                {
                  label: 'Remove',
                  destructive: true,
                  disabled: removing,
                  onSelect: handleRemove,
                  confirm: {
                    title: 'Deregister account',
                    description: (
                      <>
                        Deregister {account.displayName}? In-flight orders will complete but no new
                        orders can be placed.
                      </>
                    ),
                  },
                },
              ]}
            />
          </div>
        )}
      </div>

      {account.isActive && blockedReason && (
        <p
          className="mt-1 text-xs text-muted-foreground"
          data-testid={`account-blocked-reason-${account.id}`}
        >
          {blockedReason}
        </p>
      )}

      {account.isActive && !isOffline && (
        <FormDialog
          open={editing}
          onOpenChange={setEditing}
          title={`Edit ${account.displayName} keys`}
        >
          <EditCredentialsForm account={account} onDone={() => setEditing(false)} />
        </FormDialog>
      )}
    </div>
  );
}

/**
 * The "Add Account" form (display name + broker select + credential fields). Self-contained:
 * owns its form state and registers via the trading client.
 */
type AddAccountValues = {
  displayName: string;
  brokerType: string;
  mode: AccountMode | '';
} & CredentialState;

const ADD_ACCOUNT_DEFAULTS: AddAccountValues = {
  displayName: '',
  brokerType: '1',
  mode: '',
  ...EMPTY_CREDENTIALS,
};

function addAccountSchema(brokerType: BrokerType) {
  return z
    .object({
      displayName: z.string().min(1, 'Display name is required'),
      brokerType: z.string(),
      // No default: registering an account without an explicit mode must be impossible.
      mode: z.custom<AccountMode | ''>(
        (v) => v === 'paper' || v === 'live',
        'Choose paper or live',
      ),
    })
    .merge(credentialSchema(brokerType));
}

export function AddAccountForm({
  className = 'space-y-3',
  onDone,
}: {
  className?: string;
  /** Called after a successful registration (e.g. to close the containing modal). */
  onDone?: () => void;
}) {
  const { setSelectedAccountId, refreshAccounts, liveBlockedReason } = useAccountContext();
  const [error, setError] = React.useState<string | null>(null);
  // The resolver reads the broker via a ref (set by the Select below), not a baked-in schema, so
  // each validation runs against the currently-selected broker without rewiring the form instance.
  const brokerTypeRef = React.useRef<BrokerType>(BrokerType.ALPACA);
  const {
    control,
    handleSubmit,
    setValue,
    reset,
    formState: { isSubmitting, errors },
  } = useForm<AddAccountValues>({
    resolver: (values, context, options) =>
      zodResolver(addAccountSchema(brokerTypeRef.current))(values, context, options),
    defaultValues: ADD_ACCOUNT_DEFAULTS,
  });

  // Watched only to drive CredentialFields' rendered field set — validation reads brokerTypeRef
  // above, not this value, so a re-render lag between the two is harmless.
  const brokerType = useWatch({ control, name: 'brokerType' });
  const creds = useWatch({ control, name: CREDENTIAL_KEYS });

  React.useEffect(() => () => reset(ADD_ACCOUNT_DEFAULTS), [reset]);

  function handleCredsChange(next: CredentialState) {
    CREDENTIAL_KEYS.forEach((key) => setValue(key, next[key]));
  }

  async function onSubmit(values: AddAccountValues) {
    setError(null);
    try {
      const brokerTypeNum = parseInt(values.brokerType, 10) as BrokerType;
      const { account } = await tradingClient.registerBrokerAccount({
        displayName: values.displayName,
        brokerType: brokerTypeNum,
        credentialsJson: buildCredentialsJson(brokerTypeNum, values),
        tradingMode: toPbTradingMode(values.mode || null),
      });
      await refreshAccounts();
      if (account?.id) {
        setSelectedAccountId(account.id);
      }
      reset(ADD_ACCOUNT_DEFAULTS);
      onDone?.();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to add account');
    }
  }

  return (
    <form onSubmit={handleSubmit(onSubmit)} className={className}>
      <Controller
        control={control}
        name="displayName"
        render={({ field, fieldState }) => (
          <Field>
            <Input placeholder="Display name" required disabled={isSubmitting} {...field} />
            <FieldError errors={[fieldState.error]} />
          </Field>
        )}
      />
      <Controller
        control={control}
        name="brokerType"
        render={({ field }) => (
          <Select
            value={field.value}
            onValueChange={(v) => {
              field.onChange(v);
              brokerTypeRef.current = parseInt(v, 10) as BrokerType;
              handleCredsChange(EMPTY_CREDENTIALS);
            }}
          >
            <SelectTrigger>
              <SelectValue placeholder="Broker" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem value="1">Alpaca</SelectItem>
              <SelectItem value="2">IBKR</SelectItem>
              <SelectItem value="3">Offline</SelectItem>
            </SelectContent>
          </Select>
        )}
      />

      <Controller
        control={control}
        name="mode"
        render={({ field, fieldState }) => (
          <Field>
            <ToggleGroup
              type="single"
              variant="outline"
              aria-label="Account mode"
              value={field.value}
              onValueChange={(v) => v && field.onChange(v)}
              disabled={isSubmitting}
              className="grid w-full grid-cols-2 gap-2"
            >
              <ToggleGroupItem value="paper">{MODE_LABEL.paper}</ToggleGroupItem>
              <ToggleGroupItem value="live" disabled={!!liveBlockedReason}>
                {MODE_LABEL.live}
              </ToggleGroupItem>
            </ToggleGroup>
            {liveBlockedReason && (
              <p className="text-xs text-muted-foreground" data-testid="live-mode-blocked-reason">
                {liveBlockedReason}
              </p>
            )}
            <FieldError errors={[fieldState.error]} />
          </Field>
        )}
      />

      <CredentialFields
        brokerType={parseInt(brokerType ?? '1', 10) as BrokerType}
        creds={credsFromWatch(creds)}
        onChange={handleCredsChange}
        errors={errors}
      />

      {error && <p className="text-xs text-destructive">{error}</p>}

      {onDone ? (
        <div className="flex justify-end gap-2">
          <Button type="button" variant="outline" onClick={onDone} disabled={isSubmitting}>
            Cancel
          </Button>
          <Button type="submit" disabled={isSubmitting}>
            {isSubmitting ? 'Adding...' : 'Add Account'}
          </Button>
        </div>
      ) : (
        <Button type="submit" className="w-full" disabled={isSubmitting}>
          {isSubmitting ? 'Adding...' : 'Add Account'}
        </Button>
      )}
    </form>
  );
}
