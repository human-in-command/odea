
import { isCard, isContent, isToReview, cardTitle, isUntitledDiagram, lines } from './decks-blocks-pure.ts';
import { blockChoices } from './decks-choices-pure.ts';
import { textPreview, laidOutRows } from './decks-review-pure.ts';
import { recommendedKey } from './decks-answer-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';

export type DeckBlock = import('./decks-blocks-pure.ts').DeckBlock;
export type DeckChoice = import('./decks-choices-pure.ts').DeckChoice;
export type TableGroup = { ids: number[], choices: DeckChoice[] };

export const TABLE_MIN = 3;

const ROW_LINE_MAX = 80;

const choicesOf = (b: DeckBlock): DeckChoice[] => blockChoices((b as Parameters<typeof blockChoices>[0]));

const showsMedia = (b: DeckBlock) => b.type === 'attachment' || /!\[[^\]]*\]\(/.test(String(b.content || ''));

function keptAsCards(blocks: DeckBlock[]): Set<number> {
  const out = new Set(blocks.filter(showsMedia).map((b) => b.id));
  for (const row of laidOutRows(blocks, blocks)) {
    if (row.length > 1) for (const b of row) out.add(b.id);
  }
  for (const b of blocks) if (isContent(b) && !b.archived) out.add((b.panel as number));
  return out;
}

// Group across all blocks (not filtered view) so deciding a row never dissolves its table.
export function tableGroups(blocks: readonly DeckBlock[] | null | undefined): Map<number, TableGroup> {
  const out: Map<number, TableGroup> = new Map();
  let run: TableGroup = { ids: [], choices: [] };
  let runKey = '';
  let advised = false;
  const close = () => {
    if (advised && run.ids.length >= TABLE_MIN) for (const id of run.ids) out.set(id, run);
    run = { ids: [], choices: [] };
    runKey = '';
    advised = false;
  };
  const cards = keptAsCards([...(blocks || [])]);
  for (const b of blocks || []) {
    if (isContent(b)) continue;
    const choices = isCard(b) && !cards.has(b.id) ? choicesOf(b) : [];
    if (!choices.length) { close(); continue; }
    const key = JSON.stringify(choices.map((c) => [c.key, c.label, !!c.resumes]));
    if (key !== runKey) { close(); runKey = key; run.choices = choices; }
    run.ids.push(b.id);
    if (recommendedKey(b)) advised = true;
  }
  close();
  return out;
}

export function tableSegments(shown: readonly DeckBlock[], groups: Map<number, TableGroup>): { group: TableGroup | null, blocks: DeckBlock[] }[] {
  const out: { group: TableGroup | null, blocks: DeckBlock[] }[] = [];
  for (const b of shown) {
    const group = groups.get(b.id) || null;
    const last = out[out.length - 1];
    if (last && last.group === group) last.blocks.push(b);
    else out.push({ group, blocks: [b] });
  }
  return out;
}

const plain = (text: string) => textPreview({ id: 0, content: text }).excerpt;

// Rank across all blocks so diagram numbers stay stable under filters.
export function diagramRanks(blocks: readonly DeckBlock[] | null | undefined): Map<number, number> {
  const out: Map<number, number> = new Map();
  for (const b of blocks || []) {
    if (isUntitledDiagram(b)) out.set(b.id, out.size + 1);
  }
  return out;
}

export function diagramName(rank?: number): string {
  return rank ? tp('te.diagram_n', { n: rank }) : tp('te.diagram');
}

export function rowText(b: DeckBlock, rank?: number): { title: string, line: string, more: boolean } {
  const l = lines(b).filter((x) => x.trim());
  if (isUntitledDiagram(b)) {
    const caption = String((b as { caption?: unknown }).caption || '').trim();
    if (caption) return { title: caption, line: '', more: false };
    return { title: diagramName(rank), line: '', more: false };
  }
  const line = plain(l[1] || '');
  const title = cardTitle(b) || plain(l[0] || '') || `#${b.id}`;
  return { title, line, more: l.length > 2 || Math.max(title.length, line.length) > ROW_LINE_MAX };
}

export function recommendedCounts(blocks: readonly DeckBlock[], choices: readonly DeckChoice[]): { key: string, label: string, n: number }[] {
  const keys = blocks.map(recommendedKey);
  return choices.map((c) => ({ key: c.key, label: c.label, n: keys.filter((k) => k === c.key).length }))
    .filter((x) => x.n > 0);
}

export function followVerdicts(blocks: readonly DeckBlock[]): { block_id: number, status: string, version: number | undefined }[] {
  return blocks.flatMap((b) => {
    const status = recommendedKey(b);
    return status && isToReview(b) ? [{ block_id: b.id, status, version: b.version }] : [];
  });
}
