
import { api, fmtHM } from '../core/core.js';
import { tp } from '../i18n/i18n-pure.js';
import { formatShortDayDateTime } from '../core/formats-pure.js';
import { FOREST_SHOWN_MS, FOREST_WINDOW_MS } from './network-forest-pure.js';
import { HELD_MS, addContext, dropContext, heldAfter, retryDelay, nextRead, trimmed } from './network-forest-history-pure.js';
import { backed, barPart, played } from './network-forest-time-pure.js';

const FLIGHT_MS = 1400;
const READ_MS = 30000, PLAY_RATE = 60;
const DAY_PLAY_RATE = 720, DAY_PLAY_SKIP_MS = 100 * 60000;

/** @type {Map<number, any>} */
export const messages = new Map();
/** @type {import('./network-forest-history-pure.js').Contexts} */
export const contexts = new Map();
/** @type {Map<number, {opened: number, closed: number}>} */
export const opened = new Map();
/** @type {Map<string, any>} */
export const lives = new Map();
/** @returns {boolean} */
export const livesWanted = () => localStorage.getItem('odea_forest_new') !== '0';
/** @type {'none' | 'ok' | 'failed'} */
let livesState = 'none';
/** @returns {'none' | 'ok' | 'failed'} */
export const livesAnswer = () => livesState;
let reading = false, retryAt = 0, failures = 0, flyingUntil = 0;
let held = /** @type {import('./network-forest-history-pure.js').Span|null} */ (null);

let viewed = /** @type {number|null} */ (null), playedAt = /** @type {number|null} */ (null), bound = false,
  barCut = /** @type {number|null|undefined} */ (undefined);
let first = 0, moved = false;

function send(/** @type {any} */ m) {
  m.sentAt = performance.now();
  flyingUntil = m.sentAt + FLIGHT_MS;
}

export function keep(/** @type {any} */ m, live = false) {
  if (messages.has(m.id) && !(m.readers && !messages.get(m.id).readers)) return;
  const kept = { ...m, sentAt: messages.get(m.id)?.sentAt };
  messages.set(m.id, kept);
  if (live && Date.now() - kept.at < READ_MS) send(kept);
}

export function noteForestMessages(/** @type {any[]} */ items) {
  for (const m of items) keep({ id: m.id, thread: m.thread_id, code: m.session_code, at: Date.parse(m.created_at) }, true);
}

export function readHistory(/** @type {number} */ at) {
  const now = Date.now();
  if (reading || performance.now() < retryAt) return;
  // Request extra span for past history below looked-at instant.
  const read = nextRead(held, at, now, Math.max(FOREST_SHOWN_MS, now - at, first ? now - first : 0) + 2 * 60 * 60 * 1000);
  if (!read) return;
  reading = true;
  const until = read.until === null ? '' : `&until=${new Date(read.until).toISOString()}`;
  const asked = livesWanted();
  const withLives = asked ? '&with_lives=true' : '';
  api('GET', `/api/v3/ui/message-history?window_h=${read.hours}${until}&with_context=true${withLives}`).then((r) => {
    /** @type {import('../../../tests/front/types/api.generated.js').Reply<'GET /api/v3/ui/message-history'>} */
    const reply = r;
    for (const m of reply.messages || []) {
      // Animate only messages newer than the previously held window.
      keep({ id: m.id, thread: m.thread_id, code: m.author_code, readers: m.reader_codes, human: m.author_human, at: Date.parse(m.at) },
        held !== null && Date.parse(m.at) > held.to);
    }
    for (const t of reply.threads || []) {
      opened.set(t.thread_id, { opened: Date.parse(t.opened_at), closed: t.closed_at ? Date.parse(t.closed_at) : Infinity });
    }
    addContext(contexts, reply.context);
    for (const l of reply.lives?.sessions || []) lives.set(l.session_code, l);
    if (asked && reply.lives) livesState = 'ok';
    dropContext(contexts, at - HELD_MS);
    failures = 0;
    held = trimmed(heldAfter(held, { since: Date.parse(reply.since), until: Date.parse(reply.until),
      nextUntil: reply.next_until ? Date.parse(reply.next_until) : null }), at);
    for (const [id, m] of messages) if (Math.abs(m.at - at) > HELD_MS) messages.delete(id);
  }).catch(() => {
    retryAt = performance.now() + retryDelay(++failures);
    if (asked && livesState === 'none') livesState = 'failed';
  }).finally(() => { reading = false; });
}

export const historyFailed = () => failures > 0 && held === null;

export const flying = () => performance.now() < flyingUntil + 100;

function goBack(/** @type {number} */ ms) {
  const now = Date.now();
  moved = true;
  viewed = backed(viewed, now, ms, now - first);
}

function togglePlay() {
  if (playedAt !== null) { playedAt = null; return; }
  if (viewed === null) goBack(livesWanted() ? Date.now() - first - DAY_PLAY_SKIP_MS : FOREST_WINDOW_MS);
  moved = true;
  playedAt = performance.now();
}

/**
 * @param {number} now @param {number|null} cut @param {number|null} sliceEnd
 * @param {number} since
 */
export function lookedAt(now, cut, sliceEnd, since) {
  first = since;
  if (cut !== barCut) {
    barCut = cut;
    viewed = sliceEnd === null ? null : Math.min(sliceEnd, now);
    playedAt = null;
    moved = false;
  }
  // Advance playback at most once per frame even if queried repeatedly.
  if (playedAt !== null && viewed !== null && performance.now() - playedAt > 8) {
    const clock = performance.now(), from = viewed, next = played(from, now, (clock - playedAt) * (livesWanted() ? DAY_PLAY_RATE : PLAY_RATE));
    // Re-animate messages crossed while playing.
    for (const m of messages.values()) if (m.at > from && m.at <= next.upTo) send(m);
    viewed = next.viewed;
    playedAt = viewed === null ? null : clock;
  }
  return viewed === null ? now : viewed;
}

let followed = false;

export function followBar(/** @type {number} */ now, /** @type {number} */ at) {
  if (!moved && (barCut !== null || (viewed === null && !followed))) return;
  followed = viewed !== null;
  const part = `${barPart(now, at, now - first) * 100}%`;
  const cursor = /** @type {HTMLElement|null} */ (document.querySelector('#ov-frise .ov-f-cursor'));
  const trace = /** @type {HTMLElement|null} */ (document.querySelector('#ov-frise .ov-f-trace'));
  const note = /** @type {HTMLElement|null} */ (document.querySelector('#ov-frise .ov-f-note'));
  const button = document.querySelector('#ov-frise .ov-reading');
  button?.classList.toggle('on', playedAt !== null);
  button?.setAttribute('aria-label', tp(playedAt !== null ? 'net.pause_replay' : 'net.replay_period'));
  if (cursor) cursor.style.left = part;
  if (trace) trace.style.width = part;
  if (!note) return;
  note.hidden = viewed === null;
  // Beyond 24h, include date because time of day alone is ambiguous.
  const time = now - at < 24 * 3600000 ? fmtHM.format(new Date(at)) : formatShortDayDateTime(new Date(at));
  if (note.textContent !== time) note.textContent = time;
  note.style.left = part;
}

export const playing = () => playedAt !== null;
export const barMoved = () => moved;

export function resetBarMoved() {
  playedAt = null;
  moved = false;
}

/**
 * @param {() => boolean} shows
 */
export function bindTime(shows) {
  if (bound) return;
  bound = true;
  document.addEventListener('click', (ev) => {
    if (!/** @type {Element} */ (ev.target).closest?.('.ov-f-end')) return;
    viewed = null;
    playedAt = null;
    moved = false;
    document.querySelector('.ov-reading')?.classList.remove('on');
  }, true);
  // Capture play button so forest scrubs continuously instead of jumping by slice.
  document.addEventListener('click', (ev) => {
    const button = /** @type {Element} */ (ev.target).closest?.('.ov-reading');
    if (!button || !shows()) return;
    ev.stopImmediatePropagation();
    togglePlay();
    button.classList.toggle('on', playedAt !== null);
  }, true);
}
