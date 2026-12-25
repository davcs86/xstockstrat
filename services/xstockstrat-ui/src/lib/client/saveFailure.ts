import { Code, ConnectError } from '@connectrpc/connect';
import { saveFailure, type SaveFailure } from '@hom3lab/tenant-kit-ui';

// What the kit's `saveFailure` reads each outcome from, so its fixed words are used and never copied.
const SIGNED_OUT = 401;
const TOO_MANY = 429;
const SERVER_ERROR = 500;
const NO_ANSWER = 504;

// The write may or may not have been stored when one of these comes back.
const UNKNOWN_OUTCOME = new Set([
  Code.DeadlineExceeded,
  Code.Unavailable,
  Code.Canceled,
  Code.Aborted,
  Code.Unknown,
  Code.Internal,
]);

// The service refused the write and said why; its words are about the form.
const REFUSALS = new Set([
  Code.InvalidArgument,
  Code.FailedPrecondition,
  Code.AlreadyExists,
  Code.NotFound,
  Code.PermissionDenied,
  Code.OutOfRange,
]);

const kit = (status: number | undefined, online: boolean): SaveFailure =>
  saveFailure(
    { type: 'error', status, error: { status: status ?? SERVER_ERROR, message: '' } },
    online,
  ) as SaveFailure;

// The service answered with words of its own: no `cause` (a failed request has one) and not a cancelled call.
const said = (failed: ConnectError): string =>
  failed.cause === undefined && failed.code !== Code.Canceled ? failed.rawMessage.trim() : '';

/** The kit's failure, followed by what the service said, when it said something. */
function withServiceWords(failure: SaveFailure, failed: ConnectError): SaveFailure {
  const words = said(failed);
  return words
    ? { ...failure, sentence: `${failure.sentence} The service said: ${words}` }
    : failure;
}

/**
 * What to tell the person of a Connect write that failed: the kit's fixed failure, or the service's own sentence
 * for a refusal. `once` marks a write that must not repeat (placing an order): anything that leaves its outcome
 * unknown is then "No answer", never a plain "try again". The service's words are kept beside the kit's: trading
 * reports a broker's rejection with a code that reads as an unknown outcome.
 */
export function connectSaveFailure(
  error: unknown,
  online: boolean,
  once = false,
): SaveFailure | string {
  const failed = ConnectError.from(error);
  if (REFUSALS.has(failed.code)) return failed.rawMessage;
  if (failed.code === Code.Unauthenticated) return kit(SIGNED_OUT, true);
  if (failed.code === Code.ResourceExhausted) return kit(TOO_MANY, true);
  if (once && UNKNOWN_OUTCOME.has(failed.code))
    return withServiceWords(kit(NO_ANSWER, true), failed);
  if (!online) return kit(undefined, false);
  if (failed.code === Code.DeadlineExceeded) return kit(NO_ANSWER, true);
  return withServiceWords(kit(SERVER_ERROR, true), failed);
}

/** Whether nobody can tell that the write was stored. */
export const isNoAnswer = (failure: SaveFailure | string): boolean =>
  typeof failure !== 'string' && failure.outcome === 'no-answer';
