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
 * @template {SectionThread} T
 * @typedef {ThreadSection & {items: T[], unread: number}} ClassifiedSection
 */

const QUIET_MS = 24 * 3600 * 1000;

const SECTIONS = [
  { key: 'epingles', get title() { return tp('sec.pinned'); }, foldedByDefault: false },
  { key: 'miens', get title() { return tp('sec.mine'); }, foldedByDefault: false },
  // Never fold open team threads under "Between agents".
  { key: 'equipe', get title() { return tp('sec.team_join'); }, foldedByDefault: false },
  { key: 'attente', get title() { return tp('sec.waiting'); }, foldedByDefault: true },
  { key: 'fond', get title() { return tp('sec.background'); }, foldedByDefault: true },
  { key: 'calmes', get title() { return tp('sec.quiet'); }, foldedByDefault: true },
  { key: 'clos', get title() { return tp('sec.closed'); }, foldedByDefault: false },
  // Quiet threads between agents stay in agents, not calmes.
  { key: 'agents', get title() { return tp('sec.agents'); }, foldedByDefault: true },
];

// Thread list uses French mark kinds; For You uses English contract names.
/** @type {Record<string, string>} */
const WIRE_KINDS = { pin: 'epingle', waiting: 'attente', background: 'fond' };

/**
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
 * @param {number|null|undefined} lastId
 * @param {number|null|undefined} [seenUpTo]
 * @returns {boolean}
 */
export function isUnread(lastId, seenUpTo) {
  return !!lastId && lastId > (seenUpTo || 0);
}

/**
 * Silent messages do not expose the visible author; fall back to last_visible_message_id.
 * @param {SectionThread|number|null|undefined} thread
 * @param {number} [seen]
 * @param {string|null} [moi]
 * @returns {boolean}
 */
export function isNew(thread, seen, moi) {
  // Without strictNullChecks, this branch needs an explicit cast.
  if (!thread || typeof thread !== 'object') return isUnread(/** @type {number} */ (thread), seen);
  if (!Object.prototype.hasOwnProperty.call(thread, 'last_visible_message_id')) {
    return isUnread(thread.last_message_id, seen);
  }
  if (moi && !thread.last_message_silent && thread.last_message_author && thread.last_message_author === moi) return false;
  return isUnread(thread.last_visible_message_id, seen);
}

/**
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

export const MARKS = [
  { kind: 'epingle', get action() { return tp('sec.mark_pin'); }, section: 'epingles',
    get help() { return tp('sec.mark_pin_help'); } },
  { kind: 'attente', get action() { return tp('sec.mark_wait'); }, section: 'attente',
    get help() { return tp('sec.mark_wait_help'); } },
  { kind: 'fond', get action() { return tp('sec.mark_bg'); }, section: 'fond',
    get help() { return tp('sec.mark_bg_help'); } },
];

export const NOTE_MAX = 120;

/**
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
 * @param {string|null|undefined} currentOne
 * @returns {BrandItem[]}
 */
export function brandItems(currentOne) {
  return MARKS.map((m) => (m.kind === currentOne
    ? { ...m, checked: true, help: tp('sec.mark_remove') }
    : { ...m, checked: false }));
}

/**
 * @param {{kind: string, checked?: boolean}} it
 * @returns {string|null}
 */
export function clickGesture(it) {
  return it.checked ? null : it.kind;
}

/**
 * @param {string|null|undefined} since
 * @param {number} nowMs
 * @returns {string}
 */
export function sinceDays(since, nowMs) {
  // Trim sub-ms digits for browsers whose Date.parse rejects >3 fraction digits.
  const ms = Date.parse(String(since || '').replace(/(\.\d{3})\d+/, '$1'));
  if (!Number.isFinite(ms)) return '';
  const j = Math.floor((nowMs - ms) / (24 * 3600 * 1000));
  return j >= 1 ? tp('sec.since_days', { n: j }) : tp('sec.since_today');
}

/**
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
 * @param {{key: string, foldedByDefault?: boolean}} section
 * @param {Record<string, unknown>|null|undefined} preferences
 * @returns {boolean}
 */
export function isFolded(section, preferences) {
  const v = preferences && preferences[section.key];
  return typeof v === 'boolean' ? v : !!section.foldedByDefault;
}

/**
 * @param {{key: string, unread?: number, items?: unknown[]}} section
 * @param {boolean} folded
 * @param {string} lang
 * @returns {string}
 */
export function sectionHeaderRenderSig(section, folded, lang) {
  const point = folded && (section.unread || 0) > 0;
  return `${section.key}|${folded ? 1 : 0}|${(section.items || []).length}|${point ? 1 : 0}|${lang}`;
}

/**
 * @param {SectionThread & {
 *   id?: number|null, subject?: string|null, goal?: string|null, messages_count?: number|null,
 *   dimmed?: boolean|null, nested?: boolean|null, access?: string|null, access_reason?: string|null,
 *   team_visibility?: string|null, has_working_agent?: boolean|null, has_background_job?: boolean|null,
 *   team?: {organization?: string|null}|null,
 *   next_wakeup?: {number?: number|null, at?: string|null}|null,
 *   mandate?: {mode?: string|null, holder?: string|{handle?: string|null, name?: string|null}|null}|null,
 *   participants?: Array<{handle?: string|null, name?: string|null, session_code?: string|null,
 *     session_role?: string|null, agent_type?: string|null, repo?: string|null, messages?: number|null}|null>|null
 * }} t
 * @param {{
 *   selected?: boolean, unread?: boolean, working?: boolean, bgJob?: boolean,
 *   bgLabel?: string, diamondState?: string, ageText?: string,
 *   spaceLabel?: string|null, takesPart?: boolean, lang?: string
 * }} ctx
 * @returns {string}
 */
export function threadItemRenderSig(t, ctx) {
  const mark = t.mark && typeof t.mark === 'object' ? /** @type {{kind?: string, note?: string|null, since?: string|null, depuis?: string|null}} */ (t.mark) : null;
  const parts = (t.participants || []).map((p) => (p ? [
    p.handle || '', p.name || '', p.session_code || '', p.session_role || '',
    p.agent_type || '', p.repo || '', p.messages || 0,
  ] : null));
  return JSON.stringify([
    t.id ?? null,
    t.subject || '',
    t.goal || '',
    t.state || '',
    t.messages_count || 0,
    !!t.dimmed,
    !!t.nested,
    t.scope || '',
    t.team_visibility || '',
    t.team && t.team.organization ? t.team.organization : '',
    t.access || '',
    t.access_reason || '',
    !!ctx.selected,
    !!ctx.unread,
    !!ctx.working,
    !!ctx.bgJob,
    ctx.bgLabel || '',
    ctx.diamondState || '',
    ctx.ageText || '',
    ctx.spaceLabel || '',
    !!ctx.takesPart,
    ctx.lang || '',
    brandOf(t) || '',
    mark ? mark.note || '' : '',
    mark ? (mark.since || mark.depuis || '') : '',
    t.next_wakeup ? [t.next_wakeup.number || 0, t.next_wakeup.at || ''] : null,
    t.mandate && t.mandate.holder ? (typeof t.mandate.holder === 'string'
      ? [t.mandate.mode || '', t.mandate.holder, '']
      : [t.mandate.mode || '', t.mandate.holder.handle || '', t.mandate.holder.name || '']) : null,
    parts,
  ]);
}
