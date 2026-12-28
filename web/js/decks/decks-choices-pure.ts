
import { tn, tp } from '../i18n/i18n-pure.js';

export type DeckChoice = { key: string, label: string, resumes: boolean };

export type ChoiceHolder = { choices?: ReadonlyArray<{ key?: unknown, label?: unknown, resume?: unknown, default?: unknown }> | null } | null | undefined;

/** One filter of the view: its identifier and its label. */
export type FilterEntry = [string, string];

export type KeyAction = { status?: string, later?: boolean, move?: number, remark?: boolean, view?: boolean } | null;

export const LABELS: Record<string, string> = {
  get to_review() { return tp('trv.st_to_see'); },
  get kept() { return tp('trv.st_kept'); },
  get discarded() { return tp('trv.st_discarded'); },
  get to_redo() { return tp('trv.st_redo'); },
};

/** The choices of a document that set none (server/internal/domain/content_validation.go). */
export const DEFAULT_CHOICE: readonly DeckChoice[] = Object.freeze([
  { key: 'kept', get label() { return tp('trv.st_kept'); }, resumes: false },
  { key: 'to_redo', get label() { return tp('trv.st_redo'); }, resumes: true },
  { key: 'discarded', get label() { return tp('trv.st_discarded'); }, resumes: false },
]);

export const STATUS_API_NAMES: Readonly<Record<string, string>> = Object.freeze({ a_voir: 'to_review', retenu: 'kept', ecarte: 'discarded', a_refaire: 'to_redo' });

const LETTERS: Record<string, string> = { kept: 'R', to_redo: 'F', discarded: 'E' };

const PLURALS: Record<string, string> = { kept: 'trv.flt_kept', to_redo: 'trv.st_redo', discarded: 'trv.flt_discarded' };

const RESERVED: Set<string> = new Set(['tout', 'to_review', 'captures']);

/** The known color classes; a choice set by the agent is neutral. */
const COLORS: Set<string> = new Set(['kept', 'to_redo', 'discarded', 'to_review', 'commente', 'archive']);

const DEFAULT_CHOICE_I18N: Readonly<Record<string, string>> = Object.freeze({ kept: 'trv.st_kept', to_redo: 'trv.st_redo', discarded: 'trv.st_discarded' });

export function defaultChoiceLabelKey(canonicalKey: string, isDefault: boolean): string | null {
  return isDefault ? (DEFAULT_CHOICE_I18N[canonicalKey] || null) : null;
}

export function documentChoices(doc: ChoiceHolder): DeckChoice[] { return readChoices(doc); }

export function blockChoices(b: ChoiceHolder): DeckChoice[] { return readChoices(b); }

function readChoices(o: ChoiceHolder): DeckChoice[] {
  const raw = o && Array.isArray(o.choices) ? o.choices : [];
  const seenOnes = new Set();
  const out: DeckChoice[] = [];
  for (const c of raw) {
    // Normalize stored status keys to API names so block statuses match choice buttons;
    // server translates keys back on write.
    const given = c && typeof c.key === 'string' ? c.key : '';
    const key = STATUS_API_NAMES[given] || given;
    if (!key || key === 'to_review' || seenOnes.has(key)) continue;
    seenOnes.add(key);
    const i18nKey = defaultChoiceLabelKey(key, c.default === true);
    if (i18nKey) {
      out.push({ key, get label() { return tp(i18nKey); }, resumes: !!c.resume });
    } else {
      out.push({ key, label: String(c.label || key), resumes: !!c.resume });
    }
  }
  return out;
}

export function filterId(key: string): string { return RESERVED.has(key) ? `ch_${key}` : key; }

export function filtersOf(choice: readonly DeckChoice[] = DEFAULT_CHOICE): FilterEntry[] {
  return [['tout', tp('threads.all')], ['to_review', tp('trv.st_to_see')],
    ...(choice.map((c) => [filterId(c.key), PLURALS[c.key] ? tp(PLURALS[c.key]) : c.label]) as FilterEntry[]),
    ['captures', tp('trv.flt_files')]];
}

export function usefulFilters(filters: FilterEntry[], counts: Record<string, number>, current: string | null | undefined): FilterEntry[] {
  const fixed = ['tout', 'to_review', 'captures'];
  const many = filters.filter(([key]) => !fixed.includes(key)).length > 4;
  return filters.filter(([key]) => !many || fixed.includes(key) || key === current || counts[key] > 0);
}

export function statusClass(key: string): string { return COLORS.has(key) ? key : 'neutre'; }

export function statusLabel(status: string, choice: readonly DeckChoice[] | null = DEFAULT_CHOICE): string {
  if (status === 'to_review') return LABELS.to_review;
  const c = (choice || []).find((x) => x.key === status);
  return c ? c.label : (LABELS[status] || status);
}

// Use 1-6 digits for mixed default/custom choice sets so shortcuts stay ordered.
export function choiceShortcut(c: DeckChoice, i: number, choice: readonly DeckChoice[] | null = null): string {
  const letters = !choice || choice.every((x) => LETTERS[x.key]);
  return (letters && LETTERS[c.key]) || String(i + 1);
}

export function pastLabel(choiceCount: number, noteCount: number): string {
  const shares: string[] = [];
  if (choiceCount > 0) shares.push(tn('trv.pass_choices', choiceCount));
  if (noteCount > 0) shares.push(tn('trv.pass_notes', noteCount));
  return shares.length ? tp('trv.pass_prefix', { parts: shares.join(' · ') }) : '';
}

export function clickStatus(current: string | null | undefined, clicked: string): string | null {
  if (clicked === current) return clicked === 'to_review' ? null : 'to_review';
  return clicked;
}

export function keyStroke(key: string | null | undefined, choice: readonly DeckChoice[] = DEFAULT_CHOICE): KeyAction {
  const k = key && key.length === 1 ? key.toLowerCase() : key;
  const a = (name: string): KeyAction => (choice.some((c) => c.key === name) ? { status: name } : null);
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
export function swiped(dx: number, dy: number, threshold: number = 80): 1 | -1 | null {
  const ax = Math.abs(dx);
  if (ax < threshold || ax < 1.5 * Math.abs(dy)) return null;
  return dx < 0 ? 1 : -1;
}

export function neighbor<T>(ids: T[], id: T, direction: number): T | null {
  if (!ids.length) return null;
  const i = ids.indexOf(id);
  if (i < 0) return ids[0];
  const j = i + direction;
  return j >= 0 && j < ids.length ? ids[j] : null;
}

export function nextAfter<T>(before: T[], id: T, after: T[]): T | null {
  const remainder = new Set(after);
  const i = before.indexOf(id);
  for (let j = i + 1; j < before.length; j++) if (remainder.has(before[j])) return before[j];
  if (i >= 0 && remainder.has(id) && i === before.length - 1) return id;
  for (let j = i - 1; j >= 0; j--) if (remainder.has(before[j])) return before[j];
  return after.length ? after[0] : null;
}
