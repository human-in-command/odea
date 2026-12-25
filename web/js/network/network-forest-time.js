/*
 * Odea v2 — the user's interface, network-forest-time.js:
 * the instant the forest looks at, and the messages it weaves. Only the bar of the period, its
 * play button and "now" move in time: the wheel and the fingers over the forest zoom and slide the
 * view instead. The messages of the period come from the message history when the server has it,
 * else from the last ones of each thread; those seen arriving join them.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { api, fmtHM } from '../core/core.js';
import { tp } from '../i18n/i18n-pure.js';
import { formatShortDayDateTime } from '../core/formats-pure.js';
import { FOREST_SHOWN_MS, FOREST_WINDOW_MS } from './network-forest-pure.js';
import { HELD_MS, addContext, dropContext, heldAfter, retryDelay, nextRead, trimmed } from './network-forest-history-pure.js';
import { backed, barPart, played } from './network-forest-time-pure.js';

/** How long a message takes to its readers. */
const FLIGHT_MS = 1400;
/** How long after a failed read the history is asked again, and how much faster than the clock play goes. */
const READ_MS = 30000, PLAY_RATE = 60;
const DAY_PLAY_RATE = 720, DAY_PLAY_SKIP_MS = 100 * 60000;

/** @type {Map<number, any>} the messages, by id */
export const messages = new Map();
/** @type {import('./network-forest-history-pure.js').Contexts} the context measured every few minutes */
export const contexts = new Map();
/** @type {Map<number, {opened: number, closed: number}>} when each thread was open */
export const opened = new Map();
/** @type {Map<string, any>} the life of each session of the history, by session code, when the new view asks for them */
export const lives = new Map();
/** @returns {boolean} whether the new view asks for the lives */
export const livesWanted = () => localStorage.getItem('odea_forest_new') !== '0';
/** @type {'none' | 'ok' | 'failed'} whether the lives have answered, or the read failed before any answer */
let livesState = 'none';
/** @returns {'none' | 'ok' | 'failed'} the state of the lives read */
export const livesAnswer = () => livesState;
let reading = false, retryAt = 0, failures = 0, flyingUntil = 0;
/** The span whose messages are all held. */
let held = /** @type {import('./network-forest-history-pure.js').Span|null} */ (null);

/** The instant looked at, or null for now; the clock it advances on while playing. */
let viewed = /** @type {number|null} */ (null), playedAt = /** @type {number|null} */ (null), bound = false,
  barCut = /** @type {number|null|undefined} */ (undefined);
/** Where the bar of the period starts, and whether the forest moved off what it was set to. */
let first = 0, moved = false;

/** Sends a message on its way along the ground. */
function send(/** @type {any} */ m) {
  m.sentAt = performance.now();
  flyingUntil = m.sentAt + FLIGHT_MS;
}

/** Keeps a message, sent on its way when it has just arrived. */
export function keep(/** @type {any} */ m, live = false) {
  if (messages.has(m.id) && !(m.readers && !messages.get(m.id).readers)) return;
  const kept = { ...m, sentAt: messages.get(m.id)?.sentAt };
  messages.set(m.id, kept);
  if (live && Date.now() - kept.at < READ_MS) send(kept);
}

/** The messages of a read of `/api/v3/ui/recent`. */
export function noteForestMessages(/** @type {any[]} */ items) {
  for (const m of items) keep({ id: m.id, thread: m.thread_id, code: m.session_code, at: Date.parse(m.created_at) }, true);
}

/**
 * Reads the slice of history the instant looked at calls for, if any. A server without the
 * history answers an error: no matter, it is asked again later.
 */
export function readHistory(/** @type {number} */ at) {
  const now = Date.now();
  if (reading || performance.now() < retryAt) return;
  // more than is shown, for the past under the instant looked at, however far the bar takes it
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
      // only one written since the last read goes its way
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

/** Whether the history could never be read. */
export const historyFailed = () => failures > 0 && held === null;

/** Whether a message is on its way. */
export const flying = () => performance.now() < flyingUntil + 100;

/** Looks `ms` further back (negative: forward). */
function goBack(/** @type {number} */ ms) {
  const now = Date.now();
  moved = true;
  viewed = backed(viewed, now, ms, now - first);
}

/** Plays from the instant looked at, or pauses. */
function togglePlay() {
  if (playedAt !== null) { playedAt = null; return; }
  if (viewed === null) goBack(livesWanted() ? Date.now() - first - DAY_PLAY_SKIP_MS : FOREST_WINDOW_MS);
  moved = true;
  playedAt = performance.now();
}

/**
 * The instant to show, given the one of the bar of the period (`cut`, its slice or null, and
 * `sliceEnd`, when it ends): the bar takes over when it moves. `since`, where the bar starts,
 * is as far as one goes back.
 *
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
  // once an image, however many ask
  if (playedAt !== null && viewed !== null && performance.now() - playedAt > 8) {
    const clock = performance.now(), from = viewed, next = played(from, now, (clock - playedAt) * (livesWanted() ? DAY_PLAY_RATE : PLAY_RATE));
    // a message passed while playing goes its way again
    for (const m of messages.values()) if (m.at > from && m.at <= next.upTo) send(m);
    viewed = next.viewed;
    playedAt = viewed === null ? null : clock;
  }
  return viewed === null ? now : viewed;
}

let followed = false;

/**
 * The cursor of the bar and the time over it stand at the instant looked at, once the forest
 * has moved off the slice the bar was set to.
 */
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
  // beyond a day, the hour alone would not say which one: the date goes with it
  const time = now - at < 24 * 3600000 ? fmtHM.format(new Date(at)) : formatShortDayDateTime(new Date(at));
  if (note.textContent !== time) note.textContent = time;
  note.style.left = part;
}

/** Whether the instant moves by itself. */
export const playing = () => playedAt !== null;

/**
 * The play button and "now" of the bar move in time while the forest shows (`shows`).
 *
 * @param {() => boolean} shows
 */
export function bindTime(shows) {
  if (bound) return;
  bound = true;
  // "now" goes back to the head
  document.addEventListener('click', (ev) => {
    if (!/** @type {Element} */ (ev.target).closest?.('.ov-f-end')) return;
    viewed = null;
    playedAt = null;
    moved = false;
    document.querySelector('.ov-reading')?.classList.remove('on');
  }, true);
  // the play button of the bar: here time runs on, it does not jump from slice to slice
  document.addEventListener('click', (ev) => {
    const button = /** @type {Element} */ (ev.target).closest?.('.ov-reading');
    if (!button || !shows()) return;
    ev.stopImmediatePropagation();
    togglePlay();
    button.classList.toggle('on', playedAt !== null);
  }, true);
}
