
import { tp } from '../i18n/i18n-pure.ts';
import { remarksLabel } from './decks-merge-pure.ts';
import { classifyDeckAttachment } from './decks-attachments-pure.ts';

export type CommentedBlock = { id: number, type?: string, caption?: string | null, attachment?: any, remarks?: unknown[] };

export type PartRank = { kind: 'image' | 'file', rank: number, total: number };

export function onlyOpenField(id: number): Set<number> {
  return new Set([id]);
}

export function passageAfterOpening<T extends { block: number }>(passage: T | null, id: number, draft: string): T | null {
  if (!passage || passage.block === id || String(draft || '').trim()) return passage;
  return null;
}

export function focusOfChosenPanel(mode: 'bureau' | 'mobile', id: number): { f: string } | null {
  return mode === 'bureau' ? { f: `c${id}` } : null;
}

export function remarkKeyTarget({ mode, id, archived }: { mode: string, id: number | null, archived: boolean }): 'sheet' | 'field' | 'side' {
  if (mode === 'mobile') return 'sheet';
  return id == null || archived ? 'side' : 'field';
}

function kindOfPart(c: CommentedBlock): 'image' | 'file' {
  return c.type === 'attachment' && c.attachment && classifyDeckAttachment(c.attachment) === 'image' ? 'image' : 'file';
}

export function partRank(contents: CommentedBlock[], index: number): PartRank {
  const part = contents[index];
  const kind = kindOfPart(part);
  const same = contents.filter((c) => kindOfPart(c) === kind);
  return { kind, rank: same.indexOf(part) + 1, total: same.length };
}

export function partCommentName(part: CommentedBlock, rank: PartRank): string {
  const rem = remarksLabel((part.remarks || []).length);
  const caption = String(part.caption || '').replace(/\s+/g, ' ').trim();
  if (caption) return tp('te.part_aria_caption', { cap: caption, rem });
  const what = tp(rank.kind === 'image' ? 'te.kind_image' : 'te.kind_file');
  return tp('te.part_aria_rank', { what, i: rank.rank, n: rank.total, rem });
}
