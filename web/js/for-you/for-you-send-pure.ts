const SETTLED = new Set(['already_resolved', 'thread_closed', 'thread_archived']);

export const REREAD_MS = 10000;

export type Failure = { status?: number, body?: { error?: unknown } | null };
export type Failed = { kind: 'not_sent' | 'unconfirmed', error: unknown, fixed?: boolean };
export type Outcome = { state: 'sent' | 'settled' | 'locked' } | ({ state: 'failed' } & Failed);

export function refusalVerdict(error: Failure | null | undefined): 'locked' | 'settled' | 'check' {
  if (error?.status === 401) return 'locked';
  return SETTLED.has(String(error?.body?.error)) ? 'settled' : 'check';
}

export function detailVerdict(detail: { answer?: unknown, removal?: unknown } | null | undefined): 'settled' | 'waiting' {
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

async function reread(read: () => Promise<unknown>) {
  try {
    return detailVerdict((await read() as Parameters<typeof detailVerdict>[0]));
  } catch (e) {
    return readErrorVerdict((e as Failure));
  }
}

export async function sendChecked({ failed, post, read }: { failed: boolean, post: () => Promise<unknown>, read: () => Promise<unknown> }): Promise<Outcome> {
  if (failed) {
    const before = await reread(read);
    if (before === 'unknown') return { state: 'failed', kind: 'unconfirmed', error: null };
    if (before !== 'waiting') return { state: before };
  }
  try {
    await post();
    return { state: 'sent' };
  } catch (e) {
    const verdict = refusalVerdict((e as Failure));
    if (verdict !== 'check') return { state: verdict };
    const after = await reread(read);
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
