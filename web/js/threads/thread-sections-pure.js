/*
 * Odea v2 — the user's interface, thread-sections-pure.js:
 * arranging threads into sections (the user reported that the list did not show the main
 * threads they had to manage). The thread column (thread-list.js) and the list of "For You"
 * (for-you.js) classify with the same function. The thread marks (Pinned, Waiting with a
 * note, Background), one per thread and per user, file the thread in their section.
 *
 * Pure logic, no imports (neither DOM nor network): unit tests in
 * tests/front/threads/thread-sections.test.mjs.
 */

// @ts-check

import { tp } from '../i18n/i18n-pure.js';

/**
 * @typedef {object} SectionThread
 * @property {string} [state]
 * @property {string} [scope]
 * @property {string|null} [last_activity_at]
 * @property {number|null} [last_message_id]
 * @property {(number|null)} [last_visible_message_id]
 * @property {boolean} [last_message_silent]
 * @property {string|null} [last_message_author]
 * @property {boolean} [pinned]
 * @property {({kind?: string}|null)} [mark]
 *
 * @typedef {object} ThreadSection
 * @property {string} key
 * @property {string} title
 * @property {boolean} foldedByDefault
 *
 * @typedef {object} ThreadMark
 * @property {string} kind
 * @property {string} action
 * @property {string} section
 * @property {string} help
 *
 * @typedef {object} BrandItem
 * @property {string} kind
 * @property {string} action
 * @property {string} section
 * @property {string} help
 * @property {boolean} checked
 *
 * @typedef {object} ClassifyOptions
 * @property {number} nowMs
 * @property {((t: SectionThread) => boolean)} takesPart
 * @property {((t: SectionThread) => boolean)} [isUnread]
 */

/**
 * A non-empty section: its header, its threads in the order received, how many are unread.
 * @template {SectionThread} T
 * @typedef {ThreadSection & {items: T[], unread: number}} ClassifiedSection
 */

/** Beyond this, an open thread without activity is "quiet" (strict bound). */
const QUIET_MS = 24 * 3600 * 1000;

/**
 * The sections, in their display order. A section folded by default stays so until the user
 * unfolds it (`isFolded`).
 */
const SECTIONS = [
  { key: 'epingles', get title() { return tp('sec.pinned'); }, foldedByDefault: false },
  { key: 'miens', get title() { return tp('sec.mine'); }, foldedByDefault: false },
  // A thread of my team where I am not yet: open and visible, with "join", never folded
  // under "Between agents".
  { key: 'equipe', get title() { return tp('sec.team_join'); }, foldedByDefault: false },
  { key: 'attente', get title() { return tp('sec.waiting'); }, foldedByDefault: true },
  { key: 'fond', get title() { return tp('sec.background'); }, foldedByDefault: true },
  { key: 'calmes', get title() { return tp('sec.quiet'); }, foldedByDefault: true },
  { key: 'clos', get title() { return tp('sec.closed'); }, foldedByDefault: false },
  // Last of the list, calm or not: a quiet thread between agents stays here.
  { key: 'agents', get title() { return tp('sec.agents'); }, foldedByDefault: true },
];

// The thread list serves the mark as stored (kinds `epingle`, `attente`, `fond`, date
// `depuis`), "For You" in the contract words (`pin`, `waiting`, `background`, `since`).
/** @type {Record<string, string>} */
const WIRE_KINDS = { pin: 'epingle', waiting: 'attente', background: 'fond' };

/**
 * An open thread without activity for more than 24 h? A missing or unreadable date does not
 * make a thread quiet.
 * @param {SectionThread|null|undefined} t
 * @param {number} nowMs
 * @returns {boolean}
 */
export function isQuiet(t, nowMs) {
  if (!t || t.state !== 'open') return false;
  const ms = Date.parse(t.last_activity_at || '');
  return Number.isFinite(ms) && nowMs - ms > QUIET_MS;
}

/**
 * Unread: the last message of the thread is beyond the last seen.
 * @param {number|null|undefined} lastId
 * @param {number|null|undefined} [seenUpTo]
 * @returns {boolean}
 */
export function isUnread(lastId, seenUpTo) {
  return !!lastId && lastId > (seenUpTo || 0);
}

/**
 * "new". `last_visible_message_id` is compared to the seen one when the thread carries it
 * (even null: nothing visible). Otherwise the last message, as before. The last visible
 * message of the human `moi` (handle) is not news, only when we know it: the author is
 * carried, and the last line is not silent (otherwise the author does not describe the
 * visible message). A missing field keeps the previous comparison.
 * @param {SectionThread|number|null|undefined} thread the thread, or its last message id
 * @param {number} [seen]
 * @param {string|null} [moi] the human's handle
 * @returns {boolean}
 */
export function isNew(thread, seen, moi) {
  // Cast: this branch holds no object, but the check without `strictNullChecks` does not narrow.
  if (!thread || typeof thread !== 'object') return isUnread(/** @type {number} */ (thread), seen);
  if (!Object.prototype.hasOwnProperty.call(thread, 'last_visible_message_id')) {
    return isUnread(thread.last_message_id, seen);
  }
  if (moi && !thread.last_message_silent && thread.last_message_author && thread.last_message_author === moi) return false;
  return isUnread(thread.last_visible_message_id, seen);
}

/**
 * Writing in a thread counts as reading up to that message: the seen marker advances, never
 * backwards. A missing or unreadable id changes nothing.
 * @param {number|string|null|undefined} seen
 * @param {number|string|null|undefined} messageId
 * @returns {number}
 */
export function seenAfterReading(seen, messageId) {
  const id = Number(messageId);
  const before = Number(seen) || 0;
  if (!Number.isFinite(id) || id <= 0) return before;
  return id > before ? id : before;
}

/**
 * The marks of a thread, in the order of the pushpin menu. `section`: the key of SECTIONS
 * where the mark files the thread.
 */
export const MARKS = [
  { kind: 'epingle', get action() { return tp('sec.mark_pin'); }, section: 'epingles',
    get help() { return tp('sec.mark_pin_help'); } },
  { kind: 'attente', get action() { return tp('sec.mark_wait'); }, section: 'attente',
    get help() { return tp('sec.mark_wait_help'); } },
  { kind: 'fond', get action() { return tp('sec.mark_bg'); }, section: 'fond',
    get help() { return tp('sec.mark_bg_help'); } },
];

/** The note of a waiting mark: 120 characters at most (server bound). */
export const NOTE_MAX = 120;

/**
 * The mark of a thread (`epingle`, `attente`, `fond`) or null. The mark of the view wins;
 * without it, the boolean `pinned` means "Pinned". An unknown type does not mark.
 * @param {{mark?: {kind?: string}|null, pinned?: boolean}|null|undefined} t
 * @returns {string|null}
 */
export function brandOf(t) {
  const mark = t && t.mark;
  const k = mark && mark.kind && (WIRE_KINDS[mark.kind] || mark.kind);
  if (k) return MARKS.some((m) => m.kind === k) ? k : null;
  return t && t.pinned ? 'epingle' : null;
}

/**
 * The entries of the pushpin menu: the three marks, the set one checked. Clicking it removes
 * it (a toggle; no separate removal entry, since the user wanted to click again, not another
 * option).
 * @param {string|null|undefined} currentOne
 * @returns {BrandItem[]}
 */
export function brandItems(currentOne) {
  return MARKS.map((m) => (m.kind === currentOne
    ? { ...m, checked: true, help: tp('sec.mark_remove') }
    : { ...m, checked: false }));
}

/**
 * The action of a click on a menu entry: the checked entry removes the mark (toggling a
 * checked menuitemradio is intended: the natural reflex, what is set is removed by touching
 * it), another sets its own (`null` removes; "Waiting…" first opens the note field,
 * interface side).
 * @param {{kind: string, checked?: boolean}} it
 * @returns {string|null}
 */
export function clickGesture(it) {
  return it.checked ? null : it.kind;
}

/**
 * Since when the mark has been set, in full days: "depuis aujourd’hui", "depuis 3 j".
 * Nothing if the date is missing or unreadable.
 * @param {string|null|undefined} since
 * @param {number} nowMs
 * @returns {string}
 */
export function sinceDays(since, nowMs) {
  // The server returns microseconds: some browsers only read 3 digits.
  const ms = Date.parse(String(since || '').replace(/(\.\d{3})\d+/, '$1'));
  if (!Number.isFinite(ms)) return '';
  const j = Math.floor((nowMs - ms) / (24 * 3600 * 1000));
  return j >= 1 ? tp('sec.since_days', { n: j }) : tp('sec.since_today');
}

/**
 * The section of a thread: marked first, in the section of its mark (whatever its state or
 * freshness: never Quiet nor Between agents), then closed, between agents (quiet or not), quiet, own,
 * team to join.
 * @param {SectionThread} t
 * @param {number} nowMs
 * @param {ClassifyOptions['takesPart']} takesPart
 * @returns {string}
 */
function sectionOf(t, nowMs, takesPart) {
  const k = brandOf(t);
  const marked = k && MARKS.find((m) => m.kind === k);
  if (marked) return marked.section;
  if (t.state !== 'open') return 'clos';
  const mine = takesPart(t);
  const betweenAgents = !mine && t.scope !== 'team';
  if (betweenAgents) return 'agents';
  if (isQuiet(t, nowMs)) return 'calmes';
  if (mine) return 'miens';
  return 'equipe';
}

/**
 * The non-empty sections, in the order of SECTIONS; each section keeps the order received
 * and counts its threads with unread messages (`unread`). `takesPart(t)`: is the user in the
 * thread; `isUnread(t)`: does the thread have unread messages (none by default). Nothing is
 * modified.
 * @template {SectionThread} T
 * @param {T[]} items
 * @param {ClassifyOptions} options
 * @returns {ClassifiedSection<T>[]}
 */
export function classifyThreads(items, { nowMs, takesPart, isUnread: unread = () => false }) {
  /** @type {Map<string, T[]>} */
  const byKey = new Map(SECTIONS.map((s) => [s.key, /** @type {T[]} */ ([])]));
  for (const t of items) byKey.get(sectionOf(t, nowMs, takesPart))?.push(t);
  return SECTIONS.flatMap((s) => {
    const kept = byKey.get(s.key) || [];
    return kept.length ? [{ ...s, items: kept, unread: kept.filter((t) => unread(t)).length }] : [];
  });
}

/**
 * Folded? The saved preference (`prefs[key]`, boolean) wins, otherwise the section default.
 * @param {{key: string, foldedByDefault?: boolean}} section
 * @param {Record<string, unknown>|null|undefined} preferences
 * @returns {boolean}
 */
export function isFolded(section, preferences) {
  const v = preferences && preferences[section.key];
  return typeof v === 'boolean' ? v : !!section.foldedByDefault;
}
