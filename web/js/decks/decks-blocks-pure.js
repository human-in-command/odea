// @ts-check

import { isReading } from '../documents/documents-pure.js';
import { DEFAULT_CHOICE, filterId, filtersOf } from './decks-choices-pure.js';

/** @typedef {{ id?: number, author?: unknown, by?: unknown, body?: string, anchor?: { quote?: unknown } | null, created_at?: string | null, at?: string | null } & Record<string, unknown>} BlockRemark */

/** @typedef {{ agent_type?: string } & Record<string, unknown>} RemarkAuthor */

/**
 * @typedef {{
 *   id: number,
 *   type?: string,
 *   status?: string,
 *   archived?: boolean,
 *   panel?: number | null,
 *   content?: string,
 *   heading?: string,
 *   description?: string,
 *   heading_only?: boolean,
 *   version?: number,
 *   contents?: DeckBlock[],
 *   remarks?: BlockRemark[],
 *   choices?: NonNullable<import('./decks-choices-pure.js').ChoiceHolder>['choices'],
 *   previous_verdict?: { status?: string | null, version?: number } | null,
 *   previous_content?: string,
 *   open_proposals?: unknown[],
 *   modified_by?: unknown,
 *   beside?: boolean,
 *   attachment?: DeckAttachment | null,
 *   caption?: string | null,
 *   title?: string | null,
 *   recommended?: number | null,
 *   author?: unknown,
 *   created_at?: string,
 *   modified_at?: string
 * }} DeckBlock
 */

/** @typedef {{ id: number | string, name?: string, type?: string, size?: number, deleted?: boolean }} DeckAttachment */

/** @typedef {{ head: DeckBlock | null, title: string, blocks: DeckBlock[] }} DeckSection */

/** @typedef {{ filter: string, sections: DeckSection[], cards: DeckBlock[] }} DeckView */

export const HEADING = /^\s{0,3}#{1,6}\s+\S/;


export const HEADER_MAX = 400;


/**
 * @param {DeckBlock | null | undefined} b
 * @returns {boolean}
 */
export function isHeader(b) {
  return isSection(b) || !!(b && b.heading_only);
}


/**
 * @param {DeckBlock | null | undefined} b
 * @returns {string | null}
 */
export function cardTitle(b) {
  if (!b || b.type !== 'text' || isHeader(b) || !HEADING.test(lines(b)[0] || '')) return null;
  return headerTitle(b) || null;
}


// Strip leading blank lines so blocks starting with a newline keep their heading.
/**
 * @param {DeckBlock} b
 * @returns {string[]}
 */
export function lines(b) {
  const l = String(b.content || '').replace(/\r\n?/g, '\n').split('\n');
  const i = l.findIndex((x) => x.trim());
  return i < 0 ? [] : l.slice(i);
}


/**
 * @param {DeckBlock} b
 * @returns {string}
 */
export function headerBody(b) {
  if (isSection(b) && typeof b.description === 'string') return b.description.trim();
  return lines(b).slice(1).join('\n').trim();
}


/** @param {string} s @returns {string} */
const online = (s) => s.replace(/`([^`]*)`/g, '$1').replace(/(\*\*|__|\*|_)(\S(?:.*?\S)?)\1/g, '$2').trim();


/**
 * @param {DeckBlock} b
 * @returns {string}
 */
export function headerTitle(b) {
  if (isSection(b) && typeof b.heading === 'string' && b.heading.trim()) return online(b.heading.trim());
  return online((lines(b)[0] || '').trim().replace(/^#+\s*/, '').replace(/\s+#+\s*$/, ''));
}


/**
 * @param {DeckBlock | null | undefined} b
 * @returns {boolean}
 */
export function isContent(b) { return !!b && b.panel != null; }


/**
 * @param {DeckBlock[] | null | undefined} blocks
 * @returns {DeckBlock[]}
 */
export function withPanels(blocks) {
  const list = blocks || [];
  if (!list.some(isContent)) return list;
  const ids = new Set(list.map((b) => b.id));
  const alone = list.map((b) => (isContent(b) && !ids.has(/** @type {number} */ (b.panel)) ? { ...b, panel: null } : b));
  return alone.map((b) => {
    const contents = alone.filter((x) => x.panel === b.id);
    return contents.length ? { ...b, contents } : b;
  });
}


/**
 * @param {DeckBlock | null | undefined} b
 * @returns {DeckBlock[]}
 */
export function panelContents(b) { return b ? [b, ...(b.contents || [])] : []; }


/**
 * @param {DeckBlock} b
 * @returns {boolean}
 */
export function isCard(b) { return !isHeader(b) && !isContent(b) && !b.archived; }


export const OUTLINE_OVER = 5;


/**
 * @param {readonly DeckBlock[] | null | undefined} blocks
 * @returns {boolean}
 */
export function outlineShown(blocks) { return (blocks || []).filter(isCard).length > OUTLINE_OVER; }


/**
 * @param {DeckBlock | null | undefined} b
 * @returns {boolean}
 */
export function isUntitledDiagram(b) {
  return !!b && b.type === 'text' && !b.title && /^\s{0,3}(`{3,}|~{3,})\s*mermaid\b/i.test(lines(b)[0] || '');
}


/**
 * @param {DeckBlock} b
 * @returns {boolean}
 */
export function asksDecision(b) { return isCard(b) && !!b.status; }


/**
 * @param {DeckBlock | null | undefined} b
 * @returns {boolean}
 */
export function isSection(b) { return !!b && b.type === 'section'; }


/**
 * @param {DeckBlock | null | undefined} b
 * @returns {boolean}
 */
export function isLiveSection(b) { return isSection(b) && !(/** @type {DeckBlock} */ (b)).archived; }


// Check doc.choices rather than block.section, which predates filing routes.
/**
 * @param {{ choices?: unknown } | null | undefined} doc
 * @returns {boolean}
 */
export function fileable(doc) {
  return !!doc && Array.isArray(doc.choices);
}


/**
 * @param {DeckBlock} b
 * @returns {boolean}
 */
const opensGroup = (b) => isHeader(b) && !(isSection(b) && b.archived);


/**
 * @param {DeckBlock[] | null | undefined} blocks
 * @param {(b: DeckBlock) => boolean} [opens]
 * @returns {DeckSection[]}
 */
export function sections(blocks, opens = opensGroup) {
  /** @type {DeckSection[]} */
  const out = [];
  /** @type {DeckSection | null} */
  let cur = null;
  for (const b of blocks || []) {
    if (isContent(b)) continue;
    if (opens(b)) {
      cur = { head: b, title: headerTitle(b), blocks: [] };
      out.push(cur);
      continue;
    }
    if (!cur) { cur = { head: null, title: '', blocks: [] }; out.push(cur); }
    cur.blocks.push(b);
  }
  return out;
}


/**
 * @param {DeckBlock[]} blocks
 * @param {number[] | null | undefined} ids
 * @returns {DeckBlock[]}
 */
export function onlyNew(blocks, ids) {
  /** @type {Set<number>} */
  const guard = new Set(ids || []);
  for (const b of blocks || []) if (isContent(b) && guard.has(b.id)) guard.add(/** @type {number} */ (b.panel));
  return sections(blocks).flatMap((s) => {
    const fresh = s.blocks.filter((b) => guard.has(b.id));
    const head = s.head && (fresh.length || guard.has(s.head.id)) ? [s.head] : [];
    return [...head, ...fresh.flatMap(panelContents)];
  });
}


/**
 * @param {BlockRemark | null | undefined} r
 * @returns {RemarkAuthor | null}
 */
export function remarkAuthor(r) {
  return /** @type {RemarkAuthor | null} */ ((r && (r.author || r.by)) || null);
}


// A human remark on a panel or its contents marks it handled even if still to_review.
/**
 * @param {DeckBlock} b
 * @returns {boolean}
 */
export function commentedByHuman(b) {
  return panelContents(b).some((x) => (x.remarks || []).some((r) => {
    const a = remarkAuthor(r);
    return !!(a && a.agent_type === 'human');
  }));
}


/**
 * @param {DeckBlock} b
 * @returns {boolean}
 */
export function isToReview(b) {
  return isCard(b) && b.status === 'to_review' && !commentedByHuman(b);
}


/** @param {DeckBlock} b @returns {boolean} */
const holdsFile = (b) => panelContents(b).some((x) => x.type === 'attachment' && (x === b || !x.archived));


/**
 * @param {DeckBlock} b
 * @param {string} filter
 * @param {readonly import('./decks-choices-pure.js').DeckChoice[]} choice
 * @returns {boolean}
 */
export function guard(b, filter, choice) {
  if (filter === 'captures') return holdsFile(b);
  if (filter === 'to_review') return isToReview(b);
  const c = choice.find((x) => filterId(x.key) === filter);
  if (c) return !b.archived && b.status === c.key;
  return true;
}


/**
 * @param {DeckBlock[] | null | undefined} blocks
 * @param {string} filter
 * @param {readonly import('./decks-choices-pure.js').DeckChoice[]} [choice]
 * @returns {DeckView}
 */
export function filteredView(blocks, filter, choice = DEFAULT_CHOICE) {
  const f = filtersOf(choice).some(([c]) => c === filter) ? filter : 'tout';
  const s = sections(blocks).map((x) => ({ ...x, blocks: x.blocks.filter((b) => guard(b, f, choice)) }))
    .filter((x) => f === 'tout' || x.blocks.length);
  return { filter: f, sections: s, cards: s.flatMap((x) => x.blocks) };
}


// Turn cardless sections into standalone cards on mobile so headings remain reachable.
/**
 * @param {DeckView} view
 * @returns {DeckView}
 */
export function phoneView(view) {
  const s = view.sections.map((x) => (x.head && !x.blocks.length
    ? { ...x, head: null, blocks: [x.head] } : x));
  return { ...view, sections: s, cards: s.flatMap((x) => x.blocks) };
}


/**
 * @param {DeckBlock[] | null | undefined} blocks
 * @param {readonly import('./decks-choices-pure.js').DeckChoice[]} [choice]
 * @returns {Record<string, number>}
 */
export function accounts(blocks, choice = DEFAULT_CHOICE) {
  /** @type {Record<string, number>} */
  const c = { tout: 0, to_review: 0, captures: 0 };
  for (const x of choice) c[filterId(x.key)] = 0;
  const keys = new Set(choice.map((x) => x.key));
  for (const b of blocks || []) {
    if (!isCard(b)) continue;
    c.tout++;
    if (b.status === 'to_review') { if (!commentedByHuman(b)) c.to_review++; }
    else if (b.status && keys.has(b.status)) c[filterId(b.status)]++;
    if (holdsFile(b)) c.captures++;
  }
  return c;
}


/**
 * @param {{ to_review?: unknown } | null | undefined} doc
 * @param {DeckBlock[]} blocks
 * @returns {number | null}
 */
export function leftToReview(doc, blocks) {
  if (!doc || !Number.isInteger(doc.to_review)) return null;
  return accounts(blocks).to_review;
}


/**
 * @param {Parameters<typeof isReading>[0]} doc
 * @param {DeckBlock[]} blocks
 * @returns {{ shape: string, remaining: number }}
 */
export function doneForm(doc, blocks) {
  if (isReading(doc)) return { shape: 'grand', remaining: 0 };
  const remainder = accounts(blocks).to_review;
  return { shape: remainder ? 'discret' : 'grand', remaining: remainder };
}

/**
 * @param {DeckBlock | null | undefined} b
 * @returns {('full' | 'history')[]}
 */
export function blockMenuActions(b) {
  if (!b) return [];
  /** @type {('full' | 'history')[]} */
  const actions = [];
  if (!b.archived && (isCard(b) || isContent(b) || !!b.attachment)) actions.push('full');
  if ((b.version || 1) > 1) actions.push('history');
  return actions;
}
