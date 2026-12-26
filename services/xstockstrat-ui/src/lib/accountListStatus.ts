export type AccountListStatus = 'loading' | 'failed' | 'ready';

/** A refetch without data clears the query's error, so "failed" is read from the count of failures. */
export function accountListStatus(hasData: boolean, failures: number): AccountListStatus {
  return hasData ? 'ready' : failures > 0 ? 'failed' : 'loading';
}
