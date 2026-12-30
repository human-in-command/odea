
import { isReading } from '../documents/documents-pure.ts';
import { DEFAULT_CHOICE, filterId, filtersOf } from './decks-choices-pure.ts';

export type BlockRemark = { id?: number, author?: unknown, by?: unknown, body?: string, anchor?: { quote?: unknown } | null, created_at?: string | null, at?: string | null } & Record<string, unknown>;

export type RemarkAuthor = { agent_type?: string } & Record<string, unknown>;

export type DeckBlock = {
   id: number,
   type?: string,
   status?: string,
   archived?: boolean,
   panel?: number | null,
   content?: string,
   heading?: string,
   description?: string,
   heading_only?: boolean,
   version?: number,
   contents?: DeckBlock[],
   remarks?: BlockRemark[],
   choices?: NonNullable<import('./decks-choices-pure.ts').ChoiceHolder>['choices'],
   previous_verdict?: { status?: string | null, version?: number } | null,
   previous_content?: string,
   open_proposals?: unknown[],
   modified_by?: unknown,
   beside?: boolean,
   attachment?: DeckAttachment | null,
   caption?: string | null,
   correction?: { content?: string | null, caption?: string | null, from_version?: number, rewritten?: boolean } | null,
   title?: string | null,
   recommended?: number | null,
   author?: unknown,
   created_at?: string,
   modified_at?: string,
   progress?: string | null,
   writer?: unknown,
   writing_since?: string | null,
   changed_at?: string | null,
   favorite?: boolean
 };

export type DeckAttachment = { id: number | string, name?: string, type?: string, size?: number, deleted?: boolean };

export type DeckSection = { head: DeckBlock | null, title: string, blocks: DeckBlock[] };

export type DeckView = { filter: string, sections: DeckSection[], cards: DeckBlock[] };

export const HEADING = /^\s{0,3}#{1,6}\s+\S/;


export const HEADER_MAX = 400;


export function isHeader(b: DeckBlock | null | undefined): boolean {
  return isSection(b) || !!(b && b.heading_only);
}


export function cardTitle(b: DeckBlock | null | undefined): string | null {
  if (!b || b.type !== 'text' || isHeader(b) || !HEADING.test(lines(b)[0] || '')) return null;
  return headerTitle(b) || null;
}


// Strip leading blank lines so blocks starting with a newline keep their heading.
export function lines(b: DeckBlock): string[] {
  const l = String(b.content || '').replace(/\r\n?/g, '\n').split('\n');
  const i = l.findIndex((x) => x.trim());
  return i < 0 ? [] : l.slice(i);
}


export function headerBody(b: DeckBlock): string {
  if (isSection(b) && typeof b.description === 'string') return b.description.trim();
  return lines(b).slice(1).join('\n').trim();
}


const online = (s: string): string => s.replace(/`([^`]*)`/g, '$1').replace(/(\*\*|__|\*|_)(\S(?:.*?\S)?)\1/g, '$2').trim();


export function headerTitle(b: DeckBlock): string {
  if (isSection(b) && typeof b.heading === 'string' && b.heading.trim()) return online(b.heading.trim());
  return online((lines(b)[0] || '').trim().replace(/^#+\s*/, '').replace(/\s+#+\s*$/, ''));
}


export function canBeFavorite(b: DeckBlock): boolean { return !b.archived && !isHeader(b) && !isContent(b); }


export function withFavorites(blocks: DeckBlock[], ids: readonly number[]): DeckBlock[] {
  return blocks.map((b) => (!!b.favorite === ids.includes(b.id) ? b : { ...b, favorite: ids.includes(b.id) }));
}


export function isContent(b: DeckBlock | null | undefined): boolean { return !!b && b.panel != null; }


export function withPanels(blocks: DeckBlock[] | null | undefined): DeckBlock[] {
  const list = blocks || [];
  if (!list.some(isContent)) return list;
  const ids = new Set(list.map((b) => b.id));
  const alone = list.map((b) => (isContent(b) && !ids.has((b.panel as number)) ? { ...b, panel: null } : b));
  return alone.map((b) => {
    const contents = alone.filter((x) => x.panel === b.id);
    return contents.length ? { ...b, contents } : b;
  });
}


export function panelContents(b: DeckBlock | null | undefined): DeckBlock[] { return b ? [b, ...(b.contents || [])] : []; }


export function isCard(b: DeckBlock): boolean { return !isHeader(b) && !isContent(b) && !b.archived; }


export const OUTLINE_OVER = 5;


export function outlineShown(blocks: readonly DeckBlock[] | null | undefined): boolean { return (blocks || []).filter(isCard).length > OUTLINE_OVER; }


export function isUntitledDiagram(b: DeckBlock | null | undefined): boolean {
  return !!b && b.type === 'text' && !b.title && /^\s{0,3}(`{3,}|~{3,})\s*mermaid\b/i.test(lines(b)[0] || '');
}


export function asksDecision(b: DeckBlock): boolean { return isCard(b) && !!b.status; }


export function isSection(b: DeckBlock | null | undefined): boolean { return !!b && b.type === 'section'; }


export function isLiveSection(b: DeckBlock | null | undefined): boolean { return isSection(b) && !((b as DeckBlock)).archived; }


// Check doc.choices rather than block.section, which predates filing routes.
export function fileable(doc: { choices?: unknown } | null | undefined): boolean {
  return !!doc && Array.isArray(doc.choices);
}


const opensGroup = (b: DeckBlock): boolean => isHeader(b) && !(isSection(b) && b.archived);


export function sections(blocks: DeckBlock[] | null | undefined, opens: (b: DeckBlock) => boolean = opensGroup): DeckSection[] {
  const out: DeckSection[] = [];
  let cur: DeckSection | null = null;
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


export function onlyNew(blocks: DeckBlock[], ids: number[] | null | undefined): DeckBlock[] {
  const guard: Set<number> = new Set(ids || []);
  for (const b of blocks || []) if (isContent(b) && guard.has(b.id)) guard.add((b.panel as number));
  return sections(blocks).flatMap((s) => {
    const fresh = s.blocks.filter((b) => guard.has(b.id));
    const head = s.head && (fresh.length || guard.has(s.head.id)) ? [s.head] : [];
    return [...head, ...fresh.flatMap(panelContents)];
  });
}


export function remarkAuthor(r: BlockRemark | null | undefined): RemarkAuthor | null {
  return (((r && (r.author || r.by)) || null) as RemarkAuthor | null);
}


// A human remark on a panel or its contents marks it handled even if still to_review.
export function commentedByHuman(b: DeckBlock): boolean {
  return panelContents(b).some((x) => (x.remarks || []).some((r) => {
    const a = remarkAuthor(r);
    return !!(a && a.agent_type === 'human');
  }));
}


export function isToReview(b: DeckBlock): boolean {
  return isCard(b) && b.status === 'to_review' && !commentedByHuman(b);
}


const holdsFile = (b: DeckBlock): boolean => panelContents(b).some((x) => x.type === 'attachment' && (x === b || !x.archived));


export function guard(b: DeckBlock, filter: string, choice: readonly import('./decks-choices-pure.ts').DeckChoice[]): boolean {
  if (filter === 'captures') return holdsFile(b);
  if (filter === 'to_review') return isToReview(b);
  const c = choice.find((x) => filterId(x.key) === filter);
  if (c) return !b.archived && b.status === c.key;
  return true;
}


export function filteredView(blocks: DeckBlock[] | null | undefined, filter: string, choice: readonly import('./decks-choices-pure.ts').DeckChoice[] = DEFAULT_CHOICE): DeckView {
  const f = filtersOf(choice).some(([c]) => c === filter) ? filter : 'tout';
  const s = sections(blocks).map((x) => ({ ...x, blocks: x.blocks.filter((b) => guard(b, f, choice)) }))
    .filter((x) => f === 'tout' || x.blocks.length);
  return { filter: f, sections: s, cards: s.flatMap((x) => x.blocks) };
}


// Turn cardless sections into standalone cards on mobile so headings remain reachable.
export function phoneView(view: DeckView): DeckView {
  const s = view.sections.map((x) => (x.head && !x.blocks.length
    ? { ...x, head: null, blocks: [x.head] } : x));
  return { ...view, sections: s, cards: s.flatMap((x) => x.blocks) };
}


export function accounts(blocks: DeckBlock[] | null | undefined, choice: readonly import('./decks-choices-pure.ts').DeckChoice[] = DEFAULT_CHOICE): Record<string, number> {
  const c: Record<string, number> = { tout: 0, to_review: 0, captures: 0 };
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


export function doneForm(doc: Parameters<typeof isReading>[0], blocks: DeckBlock[]): { shape: string, remaining: number } {
  if (isReading(doc)) return { shape: 'grand', remaining: 0 };
  const remainder = accounts(blocks).to_review;
  return { shape: remainder ? 'discret' : 'grand', remaining: remainder };
}

export function blockMenuActions(b: DeckBlock | null | undefined): ('full' | 'history')[] {
  if (!b) return [];
  const actions: ('full' | 'history')[] = [];
  if (!b.archived && (isCard(b) || isContent(b) || !!b.attachment)) actions.push('full');
  if ((b.version || 1) > 1) actions.push('history');
  return actions;
}
