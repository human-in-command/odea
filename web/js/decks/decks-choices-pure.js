// @ts-check

import { tn, tp } from '../i18n/i18n-pure.js';

/** @typedef {{ key: string, label: string, resumes: boolean }} DeckChoice */

/** @typedef {{ choices?: ReadonlyArray<{ key?: unknown, label?: unknown, resume?: unknown }> | null } | null | undefined} ChoiceHolder */

/** One filter of the view: its identifier and its label. @typedef {[string, string]} FilterEntry */

/** @typedef {{ status?: string, later?: boolean, move?: number, remark?: boolean, view?: boolean } | null} KeyAction */

/** @type {Record<string, string>} */
export const LABELS = {
  get to_review() { return tp('trv.st_to_see'); },
  get kept() { return tp('trv.st_kept'); },
  get discarded() { return tp('trv.st_discarded'); },
  get to_redo() { return tp('trv.st_redo'); },
};

/** The choices of a document that set none (server/internal/domain/content_validation.go). @type {readonly DeckChoice[]} */
export const DEFAULT_CHOICE = Object.freeze([
  { key: 'kept', get label() { return tp('trv.st_kept'); }, resumes: false },
  { key: 'to_redo', get label() { return tp('trv.st_redo'); }, resumes: true },
  { key: 'discarded', get label() { return tp('trv.st_discarded'); }, resumes: false },
]);

/** @type {Readonly<Record<string, string>>} */
export const STATUS_API_NAMES = Object.freeze({ a_voir: 'to_review', retenu: 'kept', ecarte: 'discarded', a_refaire: 'to_redo' });

/** @type {Record<string, string>} */
const LETTERS = { kept: 'R', to_redo: 'F', discarded: 'E' };

/** @type {Record<string, string>} */
const PLURALS = { kept: 'trv.flt_kept', to_redo: 'trv.st_redo', discarded: 'trv.flt_discarded' };

/** @type {Set<string>} */
const RESERVED = new Set(['tout', 'to_review', 'captures']);

/** The known color classes; a choice set by the agent is neutral. @type {Set<string>} */
const COLORS = new Set(['kept', 'to_redo', 'discarded', 'to_review', 'commente', 'archive']);

/** @type {Record<string, { key: string, defaults: Set<string> }>} */
const DEFAULT_CHOICE_I18N = {
  kept: { key: 'trv.st_kept', defaults: new Set(['kept', 'keep', 'retained', 'retenu', 'garder']) },
  to_redo: { key: 'trv.st_redo', defaults: new Set(['to_redo', 'to redo', 'redo', 'a_refaire', 'a refaire', 'reprendre']) },
  discarded: { key: 'trv.st_discarded', defaults: new Set(['discarded', 'discard', 'ecarte', 'ecarter']) },
};

/**
 * @param {unknown} label
 * @returns {string}
 */
function foldChoiceLabel(label) {
  return String(label || '').trim().toLowerCase().normalize('NFD').replace(/[\u0300-\u036f]/g, '');
}

/**
 * @param {string} canonicalKey
 * @param {unknown} rawLabel
 * @returns {string | null}
 */
export function defaultChoiceLabelKey(canonicalKey, rawLabel) {
  const entry = DEFAULT_CHOICE_I18N[canonicalKey];
  if (!entry) return null;
  const folded = foldChoiceLabel(rawLabel);
  return (!folded || entry.defaults.has(folded)) ? entry.key : null;
}

/**
 * @param {ChoiceHolder} doc
 * @returns {DeckChoice[]}
 */
export function documentChoices(doc) { return readChoices(doc); }

/**
 * @param {ChoiceHolder} b
 * @returns {DeckChoice[]}
 */
export function blockChoices(b) { return readChoices(b); }

/**
 * @param {ChoiceHolder} o
 * @returns {DeckChoice[]}
 */
function readChoices(o) {
  const raw = o && Array.isArray(o.choices) ? o.choices : [];
  const seenOnes = new Set();
  /** @type {DeckChoice[]} */
  const out = [];
  for (const c of raw) {
    // Normalize stored status keys to API names so block statuses match choice buttons;
    // server translates keys back on write.
    const given = c && typeof c.key === 'string' ? c.key : '';
    const key = STATUS_API_NAMES[given] || given;
    if (!key || key === 'to_review' || seenOnes.has(key)) continue;
    seenOnes.add(key);
    const i18nKey = defaultChoiceLabelKey(key, c.label);
    if (i18nKey) {
      out.push({ key, get label() { return tp(i18nKey); }, resumes: !!c.resume });
    } else {
      out.push({ key, label: String(c.label || key), resumes: !!c.resume });
    }
  }
  return out;
}

/**
 * @param {string} key
 * @returns {string}
 */
export function filterId(key) { return RESERVED.has(key) ? `ch_${key}` : key; }

/**
 * @param {readonly DeckChoice[]} [choice]
 * @returns {FilterEntry[]}
 */
export function filtersOf(choice = DEFAULT_CHOICE) {
  return [['tout', tp('threads.all')], ['to_review', tp('trv.st_to_see')],
    .../** @type {FilterEntry[]} */ (choice.map((c) => [filterId(c.key), PLURALS[c.key] ? tp(PLURALS[c.key]) : c.label])),
    ['captures', tp('trv.flt_files')]];
}

/**
 * @param {FilterEntry[]} filters
 * @param {Record<string, number>} counts
 * @param {string | null | undefined} current
 * @returns {FilterEntry[]}
 */
export function usefulFilters(filters, counts, current) {
  const fixed = ['tout', 'to_review', 'captures'];
  const many = filters.filter(([key]) => !fixed.includes(key)).length > 4;
  return filters.filter(([key]) => !many || fixed.includes(key) || key === current || counts[key] > 0);
}

/**
 * @param {string} key
 * @returns {string}
 */
export function statusClass(key) { return COLORS.has(key) ? key : 'neutre'; }

/**
 * @param {string} status
 * @param {readonly DeckChoice[] | null} [choice]
 * @returns {string}
 */
export function statusLabel(status, choice = DEFAULT_CHOICE) {
  if (status === 'to_review') return LABELS.to_review;
  const c = (choice || []).find((x) => x.key === status);
  return c ? c.label : (LABELS[status] || status);
}

// Use 1-6 digits for mixed default/custom choice sets so shortcuts stay ordered.
/**
 * @param {DeckChoice} c
 * @param {number} i
 * @param {readonly DeckChoice[] | null} [choice]
 * @returns {string}
 */
export function choiceShortcut(c, i, choice = null) {
  const letters = !choice || choice.every((x) => LETTERS[x.key]);
  return (letters && LETTERS[c.key]) || String(i + 1);
}

/**
 * @param {number} choiceCount
 * @param {number} noteCount
 * @returns {string}
 */
export function pastLabel(choiceCount, noteCount) {
  /** @type {string[]} */
  const shares = [];
  if (choiceCount > 0) shares.push(tn('trv.pass_choices', choiceCount));
  if (noteCount > 0) shares.push(tn('trv.pass_notes', noteCount));
  return shares.length ? tp('trv.pass_prefix', { parts: shares.join(' · ') }) : '';
}

/**
 * @param {string | null | undefined} current
 * @param {string} clicked
 * @returns {string | null}
 */
export function clickStatus(current, clicked) {
  if (clicked === current) return clicked === 'to_review' ? null : 'to_review';
  return clicked;
}

/**
 * @param {string | null | undefined} key
 * @param {readonly DeckChoice[]} [choice]
 * @returns {KeyAction}
 */
export function keyStroke(key, choice = DEFAULT_CHOICE) {
  const k = key && key.length === 1 ? key.toLowerCase() : key;
  /** @param {string} name @returns {KeyAction} */
  const a = (name) => (choice.some((c) => c.key === name) ? { status: name } : null);
  if (/^[1-6]$/.test(k || '')) {
    const c = choice[Number(k) - 1];
    return c ? { status: c.key } : null;
  }
  switch (k) {
    case 'r': return a('kept');
    case 'f': return a('to_redo');
    case 'e': return a('discarded');
    case ' ': return { later: true };
    case 'j': case 'ArrowDown': return { move: 1 };
    case 'k': case 'ArrowUp': return { move: -1 };
    case 'c': return { remark: true };
    default: return null;
  }
}

// Swipes only switch cards; they never decide (only buttons do).
/**
 * @param {number} dx
 * @param {number} dy
 * @param {number} [threshold]
 * @returns {1 | -1 | null}
 */
export function swiped(dx, dy, threshold = 80) {
  const ax = Math.abs(dx);
  if (ax < threshold || ax < 1.5 * Math.abs(dy)) return null;
  return dx < 0 ? 1 : -1;
}

/**
 * @template T
 * @param {T[]} ids
 * @param {T} id
 * @param {number} direction
 * @returns {T | null}
 */
export function neighbor(ids, id, direction) {
  if (!ids.length) return null;
  const i = ids.indexOf(id);
  if (i < 0) return ids[0];
  const j = i + direction;
  return j >= 0 && j < ids.length ? ids[j] : null;
}

/**
 * @template T
 * @param {T[]} before
 * @param {T} id
 * @param {T[]} after
 * @returns {T | null}
 */
export function nextAfter(before, id, after) {
  const remainder = new Set(after);
  const i = before.indexOf(id);
  for (let j = i + 1; j < before.length; j++) if (remainder.has(before[j])) return before[j];
  if (i >= 0 && remainder.has(id) && i === before.length - 1) return id;
  for (let j = i - 1; j >= 0; j--) if (remainder.has(before[j])) return before[j];
  return after.length ? after[0] : null;
}
