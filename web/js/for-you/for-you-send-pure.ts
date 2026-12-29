const SETTLED = new Set(['already_resolved', 'thread_closed', 'thread_archived']);

export const REREAD_MS = 10000;

export type Failure = { status?: number, body?: { error?: unknown } | null };
export type Failed = { kind: 'not_sent' | 'unconfirmed', error: unknown, fixed?: boolean };
export type Outcome<R = unknown> =
  | { state: 'sent', response?: R }
  | { state: 'settled' | 'locked' }
  | ({ state: 'failed' } & Failed);

export type RequestDetail = {
  answer?: unknown;
  removal?: unknown;
  answer_state?: {
    mode?: string;
    settled?: boolean;
    answers?: Array<{ user_id?: number }> | null;
    closed?: Array<{ user_id?: number }> | null;
    left?: Array<{ user_id?: number }> | null;
  } | null;
};

export function refusalVerdict(error: Failure | null | undefined): 'locked' | 'settled' | 'check' {
  if (error?.status === 401) return 'locked';
  return SETTLED.has(String(error?.body?.error)) ? 'settled' : 'check';
}

function listHasUser(list: Array<{ user_id?: number }> | null | undefined, userId: number): boolean {
  return Array.isArray(list) && list.some((entry) => entry && entry.user_id === userId);
}

export function detailVerdict(detail: RequestDetail | null | undefined, viewerUserId?: number | null): 'settled' | 'waiting' {
  const state = detail?.answer_state;
  if (state && state.mode === 'each') {
    if (detail?.removal || state.settled) return 'settled';
    if (viewerUserId != null && (listHasUser(state.answers, viewerUserId)
      || listHasUser(state.closed, viewerUserId)
      || listHasUser(state.left, viewerUserId))) {
      return 'settled';
    }
    return 'waiting';
  }
  return detail?.answer || detail?.removal ? 'settled' : 'waiting';
}

export function readErrorVerdict(error: Failure | null | undefined): 'locked' | 'settled' | 'unknown' {
  if (error?.status === 401) return 'locked';
  return error?.status === 404 ? 'settled' : 'unknown';
}

function reason(error: Failure | null | undefined) {
  const status = error?.status || 0;
  return status >= 400 && status < 500 ? error : null;
}

async function reread(read: () => Promise<unknown>, viewerUserId?: number | null) {
  try {
    return detailVerdict((await read() as RequestDetail | null | undefined), viewerUserId);
  } catch (e) {
    return readErrorVerdict((e as Failure));
  }
}

export async function sendChecked<R = unknown>({ failed, post, read, viewerUserId }: { failed: boolean, post: () => Promise<R>, read: () => Promise<unknown>, viewerUserId?: number | null }): Promise<Outcome<R>> {
  if (failed) {
    const before = await reread(read, viewerUserId);
    if (before === 'unknown') return { state: 'failed', kind: 'unconfirmed', error: null };
    if (before !== 'waiting') return { state: before };
  }
  try {
    const response = await post();
    return response !== undefined ? { state: 'sent', response } : { state: 'sent' };
  } catch (e) {
    const verdict = refusalVerdict((e as Failure));
    if (verdict !== 'check') return { state: verdict };
    const after = await reread(read, viewerUserId);
    if (after === 'waiting') return { state: 'failed', kind: 'not_sent', error: reason((e as Failure)) };
    if (after === 'unknown') return { state: 'failed', kind: 'unconfirmed', error: null };
    return { state: after };
  }
}

export function sendLabel(failed: Failed | null | undefined, letter: string | null = null): { key: string, values?: { l: string } } {
  if (failed && !failed.fixed) return { key: 'pt.retry' };
  return letter ? { key: 'pt.send_letter', values: { l: letter } } : { key: 'pt.send' };
}

export function failureKey(kind: Failed['kind']) {
  return kind === 'not_sent' ? 'pt.not_sent' : 'pt.unconfirmed';
}
