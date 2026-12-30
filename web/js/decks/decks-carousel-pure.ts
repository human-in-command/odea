import { isToReview, panelContents } from './decks-blocks-pure.ts';
import { blockChoices } from './decks-choices-pure.ts';

export type DeckBlock = import('./decks-blocks-pure.ts').DeckBlock;
export type DeckSection = import('./decks-blocks-pure.ts').DeckSection;
export type SectionJump = { head: number | null, title: string, first: number, current: boolean };
export type CarouselProgress = { position: number, total: number, left: number };

const awaitsChoice = (b: DeckBlock): boolean => isToReview(b) && blockChoices((b as Parameters<typeof blockChoices>[0])).length > 0;

export function undecidedIds(blocks: readonly DeckBlock[]): Set<number> {
  return new Set(blocks.filter(awaitsChoice).map((b) => b.id));
}

export function carouselProgress(order: readonly number[], current: number | null, blocks: readonly DeckBlock[]): CarouselProgress {
  return { position: current === null ? 0 : order.indexOf(current) + 1, total: order.length, left: undecidedIds(blocks).size };
}

export function nextUndecided(order: readonly number[], open: ReadonlySet<number>, from: number): number | null {
  const at = order.indexOf(from);
  const after = [...order.slice(at + 1), ...order.slice(0, Math.max(at, 0))];
  return after.find((id) => id !== from && open.has(id)) ?? null;
}

export function sectionJumps(sections: readonly DeckSection[], current: number | null): SectionJump[] {
  return sections.filter((s) => s.blocks.length).map((s) => ({
    head: s.head ? s.head.id : null, title: s.title, first: s.blocks[0].id,
    current: s.blocks.some((b) => b.id === current),
  }));
}

export function loadWindow(order: readonly number[], current: number | null): number[] {
  const at = current === null ? -1 : order.indexOf(current);
  return at < 0 ? [] : [at, at - 1, at + 1].filter((i) => i >= 0 && i < order.length).map((i) => order[i]);
}

export function filesToLoad(panels: readonly DeckBlock[]): DeckBlock[] {
  return panels.flatMap(panelContents).filter((b) => b.type === 'attachment' && !!b.attachment);
}
