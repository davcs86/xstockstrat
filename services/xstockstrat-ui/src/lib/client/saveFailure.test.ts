import { describe, expect, it } from 'vitest';
import { Code, ConnectError } from '@connectrpc/connect';
import { connectSaveFailure, isNoAnswer } from './saveFailure';

const outcome = (code: Code, online = true, once = false) => {
  const failure = connectSaveFailure(new ConnectError('why', code), online, once);
  return typeof failure === 'string' ? failure : failure.outcome;
};

describe('connectSaveFailure', () => {
  it("gives a refusal the service's own words", () => {
    expect(outcome(Code.InvalidArgument)).toBe('why');
    expect(outcome(Code.FailedPrecondition)).toBe('why');
    expect(outcome(Code.AlreadyExists)).toBe('why');
    expect(outcome(Code.PermissionDenied)).toBe('why');
  });

  it('maps the session, the rate limit and the server', () => {
    expect(outcome(Code.Unauthenticated)).toBe('signed-out');
    expect(outcome(Code.ResourceExhausted)).toBe('too-many-attempts');
    expect(outcome(Code.Internal)).toBe('server-error');
    expect(outcome(Code.Unavailable)).toBe('server-error');
  });

  it('says a timeout got no answer', () => {
    expect(outcome(Code.DeadlineExceeded)).toBe('no-answer');
  });

  it('says a write made with no connection was not saved', () => {
    expect(outcome(Code.Unknown, false)).toBe('offline');
  });

  it('never offers a plain retry for a write that must not repeat', () => {
    for (const code of [Code.Unavailable, Code.Unknown, Code.Internal, Code.Canceled]) {
      expect(outcome(code, true, true)).toBe('no-answer');
      expect(outcome(code, false, true)).toBe('no-answer');
    }
    expect(outcome(Code.InvalidArgument, true, true)).toBe('why');
  });

  it("keeps the service's words beside the kit's, for an answer whose code reads as an unknown outcome", () => {
    const rejected = connectSaveFailure(
      new ConnectError('broker submission failed: insufficient buying power', Code.Unknown),
      true,
      true,
    );
    expect(isNoAnswer(rejected)).toBe(true);
    expect(typeof rejected === 'string' ? rejected : rejected.sentence).toMatch(
      /Check before you try again\. The service said: broker submission failed: insufficient buying power$/,
    );
    const unavailable = connectSaveFailure(
      new ConnectError('positions not published; re-confirm to retry', Code.Unavailable),
      true,
    );
    expect(typeof unavailable === 'string' ? unavailable : unavailable.sentence).toMatch(
      /The service said: positions not published; re-confirm to retry$/,
    );
  });

  it('adds nothing for a request that failed on the way, or was cancelled', () => {
    const lost = connectSaveFailure(new TypeError('Failed to fetch'), true, true);
    expect(typeof lost === 'string' ? lost : lost.sentence).not.toContain('The service said');
    const cancelled = connectSaveFailure(new ConnectError('aborted', Code.Canceled), true, true);
    expect(typeof cancelled === 'string' ? cancelled : cancelled.sentence).not.toContain('aborted');
  });

  it('treats an error that is not a ConnectError as a failed request', () => {
    expect(isNoAnswer(connectSaveFailure(new TypeError('Failed to fetch'), true, true))).toBe(true);
    const plain = connectSaveFailure(new TypeError('Failed to fetch'), true);
    expect(typeof plain === 'string' ? plain : plain.outcome).toBe('server-error');
  });
});
