import { cardTitle, headerBody, isContent } from '../decks/decks-blocks-pure.ts';

export type AdviceBlock = {
  id?: string | number;
  panel?: number | null;
  type?: string;
  archived?: boolean;
  heading?: unknown;
  content?: unknown;
  description?: unknown;
  caption?: unknown;
};

type BlockArg = Parameters<typeof isContent>[0];
type HeaderArg = Parameters<typeof cardTitle>[0];

export function panelOfBlock(blocks: AdviceBlock[] | null | undefined, bid: string | number | null | undefined): AdviceBlock | null {
  if (!Array.isArray(blocks) || bid === null || bid === undefined) return null;
  const b = blocks.find((x) => !!x && x.id === bid);
  if (!b) return null;
  if (!isContent(b as BlockArg)) return b;
  const panel = b;
  return blocks.find((x) => !!x && x.id === panel.panel) || null;
}

export function panelQuestion(panel: AdviceBlock | null | undefined): string {
  return panel ? (cardTitle(panel as HeaderArg) || '') : '';
}

export function panelAdvice(panel: AdviceBlock | null | undefined): string {
  if (!panel || !cardTitle(panel as HeaderArg)) return '';
  return headerBody(panel as NonNullable<HeaderArg>);
}

export function panelSlideAdvice(panel: AdviceBlock | null | undefined, slideBlockId?: string | number | null): string {
  const advice = panelAdvice(panel);
  if (advice) return advice;
  if (panel && slideBlockId != null && panel.id !== slideBlockId && panel.type === 'text' && !panelQuestion(panel)) {
    return String(panel.content || '').trim();
  }
  return '';
}

export function remarkSubject(p: { rank?: number | null; block?: { caption?: unknown } | null } | null | undefined): { kind: 'caption'; text: string } | { kind: 'rank'; n: number } | null {
  const caption = p && p.block && typeof p.block.caption === 'string' ? p.block.caption.trim() : '';
  if (caption) return { kind: 'caption', text: caption };
  if (p && typeof p.rank === 'number' && p.rank > 0) return { kind: 'rank', n: p.rank };
  return null;
}
