// @ts-check

const SETTLED = new Set(['already_resolved', 'thread_closed', 'thread_archived']);

export const REREAD_MS = 10000;

/** @typedef {{ status?: number, body?: { error?: unknown } | null }} Failure */
/**
 * @typedef {{ kind: 'not_sent' | 'unconfirmed', error: unknown, fixed?: boolean }} Failed
 */
/** @typedef {{ state: 'sent' | 'settled' | 'locked' } | ({ state: 'failed' } & Failed)} Outcome */

/**
 * @param {Failure | null | undefined} error of the send
 * @returns {'locked' | 'settled' | 'check'}
 */
export function refusalVerdict(error) {
  if (error?.status === 401) return 'locked';
  return SETTLED.has(String(error?.body?.error)) ? 'settled' : 'check';
}

/**
 * @param {{ answer?: unknown, removal?: unknown } | null | undefined} detail
 * @returns {'settled' | 'waiting'}
 */
export function detailVerdict(detail) {
  return detail?.answer || detail?.removal ? 'settled' : 'waiting';
}

/**
 * @param {Failure | null | undefined} error of the read
 * @returns {'locked' | 'settled' | 'unknown'}
 */
export function readErrorVerdict(error) {
  if (error?.status === 401) return 'locked';
  return error?.status === 404 ? 'settled' : 'unknown';
}

function reason(/** @type {Failure | null | undefined} */ error) {
  const status = error?.status || 0;
  return status >= 400 && status < 500 ? error : null;
}

/** @param {() => Promise<unknown>} read */
async function reread(read) {
  try {
    return detailVerdict(/** @type {Parameters<typeof detailVerdict>[0]} */ (await read()));
  } catch (e) {
    return readErrorVerdict(/** @type {Failure} */ (e));
  }
}

/**
 * @param {{ failed: boolean, post: () => Promise<unknown>, read: () => Promise<unknown> }} send
 * @returns {Promise<Outcome>}
 */
export async function sendChecked({ failed, post, read }) {
  if (failed) {
    const before = await reread(read);
    if (before === 'unknown') return { state: 'failed', kind: 'unconfirmed', error: null };
    if (before !== 'waiting') return { state: before };
  }
  try {
    await post();
    return { state: 'sent' };
  } catch (e) {
    const verdict = refusalVerdict(/** @type {Failure} */ (e));
    if (verdict !== 'check') return { state: verdict };
    const after = await reread(read);
    if (after === 'waiting') return { state: 'failed', kind: 'not_sent', error: reason(/** @type {Failure} */ (e)) };
    if (after === 'unknown') return { state: 'failed', kind: 'unconfirmed', error: null };
    return { state: after };
  }
}

/**
 * @param {Failed | null | undefined} failed
 * @param {string | null} [letter]
 * @returns {{ key: string, values?: { l: string } }}
 */
export function sendLabel(failed, letter = null) {
  if (failed && !failed.fixed) return { key: 'pt.retry' };
  return letter ? { key: 'pt.send_letter', values: { l: letter } } : { key: 'pt.send' };
}

/** @param {Failed['kind']} kind */
export function failureKey(kind) {
  return kind === 'not_sent' ? 'pt.not_sent' : 'pt.unconfirmed';
}
