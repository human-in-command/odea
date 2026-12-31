
import { correctedPanels } from './decks-correction-pure.ts';
import { isCard } from './decks-blocks-pure.ts';
import { blockChoices, STATUS_API_NAMES } from './decks-choices-pure.ts';
import { isReadOnlyKind } from './decks-readonly-pure.ts';
import { pendingRemarkCount } from './decks-round-pure.ts';
import { isEffectiveReadOnly } from '../documents/documents-paths-pure.ts';
import { tn, tp } from '../i18n/i18n-pure.ts';

export type DeckBlock = import('./decks-blocks-pure.ts').DeckBlock;

export type Answer = { remarks?: number, draft?: string, typed?: number, blocks?: readonly DeckBlock[] | null };

export type TypedText = { id: number, text: string };

export function choicePanels(blocks: readonly DeckBlock[] | null | undefined): DeckBlock[] {
  return (blocks || []).filter((b) => isCard(b) && blockChoices(b).length > 0);
}

const chosen = (b: DeckBlock) => blockChoices(b).find((c) => c.key === b.status);

function hasHumanRemark(b: DeckBlock, inRound: ReadonlySet<number> | null) {
  return [b, ...(b.contents || [])].some((part) => (part.remarks || []).some((r) => !r.resolved_at
    && (!inRound || inRound.has(Number(r.id)))
    && (r.author as import('./decks-blocks-pure.ts').RemarkAuthor | undefined)?.agent_type === 'human'));
}

export function answerLines(blocks: readonly DeckBlock[] | null | undefined, roundRemarks?: readonly number[] | null | undefined, typedIds?: readonly number[] | null | undefined): { block: DeckBlock, kind: 'choice' | 'remark' | 'empty', label: string, note: string }[] {
  const inRound = roundRemarks ? new Set(roundRemarks) : null;
  const typed = new Set(typedIds || []);
  return choicePanels(blocks).map((block) => {
    const c = chosen(block);
    const remark = hasHumanRemark(block, inRound) || [block, ...(block.contents || [])].some((part) => typed.has(Number(part.id)));
    if (c) return { block, kind: 'choice', label: c.label, note: remark ? tp('te.answer_line_remark') : '' };
    return remark
      ? { block, kind: 'remark', label: tp('te.answer_line_remark'), note: '' }
      : { block, kind: 'empty', label: tp('te.answer_line_empty'), note: '' };
  });
}

export function emptyChoices(blocks: readonly DeckBlock[] | null | undefined) { return choicePanels(blocks).filter((b) => !chosen(b)).length; }

export function answerCount({ remarks = 0, draft = '', typed = 0, blocks = [] }: Answer = {}): number {
  return choicePanels(blocks).filter(chosen).length + remarks + typed + (draft.trim() ? 1 : 0) + correctedPanels(blocks);
}

export function answerParts({ remarks = 0, draft = '', typed = 0, blocks = [] }: Answer = {}): string {
  const counts: [string, number][] = [
    ['te.sends_choices', choicePanels(blocks).filter(chosen).length],
    ['te.sends_remarks', remarks + typed + (draft.trim() ? 1 : 0)],
    ['te.sends_corrections', correctedPanels(blocks)],
  ];
  return counts.filter(([, n]) => n).map(([key, n]) => tn(key, n)).join(', ');
}

export function typedAnswers(blocks: readonly DeckBlock[] | null | undefined, draftOf: (id: number) => string): TypedText[] {
  return (blocks || []).flatMap((b) => {
    const text = b.archived ? '' : draftOf(Number(b.id)).trim();
    return text ? [{ id: Number(b.id), text }] : [];
  });
}

export function passageLeft(cardPassage: any, blockId: number): any {
  return cardPassage && cardPassage.block === blockId ? null : cardPassage;
}

export function anchorToSend(cardPassage: any, blockId: number, kept: unknown): unknown {
  if (cardPassage && cardPassage.block === blockId) return cardPassage.anchor || null;
  return kept || null;
}

export function typedBlockIds(blocks: readonly DeckBlock[] | null | undefined, draftOf: (id: number) => string): number[] {
  return typedAnswers(blocks, draftOf).map((t) => t.id);
}

export type ReaderDetail = import('../../../tests/front/types/api.generated.js').Apiv3DeckReaderDetail;

export type ReaderSync = { reader: ReaderDetail | null, gestures: number, gestureMark: number, mustReread: boolean };

export async function readerGesture<T extends { reader?: ReaderDetail } | null | undefined>(sync: ReaderSync, read: () => unknown, request: () => Promise<T>): Promise<T> {
  if (sync.gestures > 0) sync.mustReread = true;
  sync.gestures += 1;
  sync.gestureMark += 1;
  try {
    const reply = await request();
    const reader = reply?.reader;
    if (!reader || reader.state !== sync.reader?.state) sync.mustReread = true;
    if (reader) sync.reader = reader;
    return reply;
  } finally {
    sync.gestures -= 1;
    sync.gestureMark += 1;
    if (!sync.gestures && sync.mustReread) {
      sync.mustReread = false;
      // A timer, so the caller has applied the reply before the read builds its request.
      setTimeout(read, 0);
    }
  }
}

export function adoptReadReader(sync: ReaderSync, mark: number, reader: ReaderDetail | undefined) {
  if (mark === sync.gestureMark && !sync.gestures) sync.reader = reader ?? null;
}

export function answerIsSent({ doc, reader, sendReply, threadState }: { doc: (import('./decks-round-pure.ts').RoundDoc & import('../documents/documents-names-pure.ts').DocLine) | null | undefined,
   reader: ReaderDetail | null, sendReply?: unknown, threadState: string | null }): boolean {
  if (answerElsewhere(doc)) return !!sendReply && !pendingRemarkCount(doc);
  if (!reader || reader.unsent) return false;
  // Nothing is unsent on a closed or archived deck either: filed, only an open one proves a send.
  return reader.state === 'answered' || (reader.state === 'filed' && threadState === 'open' && !doc?.archived_at);
}

export function leftEmptyNote(blocks: readonly DeckBlock[] | null | undefined): string {
  const empty = choicePanels(blocks).filter((b) => !chosen(b));
  const n = empty.length;
  if (!n) return '';
  const open = empty.filter((b) => !recommendedKey(b)).length;
  if (!open) return tn('te.left_recommended', n);
  if (open === n) return tn('te.left_asked', n);
  return tn('te.left_mixed', open, { n, m: open });
}

export function answeredAt(doc: { round?: number, rounds?: readonly { n: number, reviewed_at: string | null }[] } | null | undefined): string | null {
  return doc?.rounds?.find((r) => r.n === doc.round)?.reviewed_at || null;
}

export function recommendedKey(b: DeckBlock | null | undefined): string | null {
  const c = b && b.recommended && b.choices ? b.choices[b.recommended - 1] : null;
  return c && typeof c.key === 'string' ? STATUS_API_NAMES[c.key] || c.key : null;
}

export function answerLabels(doc: { kind?: string, archived_at?: string | null } | null | undefined) {
  const isDoc = isReadOnlyKind(doc);
  return {
    placeholder: tp(isDoc ? 'te.review_gen_ph_doc' : 'te.review_gen_ph_deck'),
    ariaLabel: tp(isDoc ? 'te.review_gen_aria_doc' : 'te.review_gen_aria_deck'),
  };
}

export function choicesElsewhere(doc: import('../documents/documents-names-pure.ts').DocLine | null | undefined): boolean { return isEffectiveReadOnly(doc); }

// Never expose the origin thread link or name unless origin_answerable is true.
export function answerElsewhere(doc: (import('../documents/documents-names-pure.ts').DocLine & { id?: unknown, origin_answerable?: boolean }) | null | undefined): { href: string | null, text: string } | null {
  if (!doc || !choicesElsewhere(doc)) return null;
  return doc.origin_answerable
    ? { href: `/threads/${Number(doc.origin_thread_id)}/doc/t${Number(doc.id)}`, text: tp('te.answer_origin') }
    : { href: null, text: tp('te.answer_ro_here') };
}

export function sentElsewhere(remaining: number | undefined) {
  return (remaining || 0) > 0 ? `${tp('te.answer_remark_sent')} ${tp('te.answer_still_waits')}` : tp('te.answer_remark_sent');
}

export type AnswerDrafts = { read(id: number): string, readDocument(id: number): string };

export type AnswerSource = { doc: Parameters<typeof answerIsSent>[0]['doc'], blocks: readonly DeckBlock[] | null | undefined, drafts: AnswerDrafts, docId: number };

export function answerOf({ doc, blocks, drafts, docId }: AnswerSource): Required<Answer> {
  return {
    remarks: pendingRemarkCount(doc),
    draft: drafts.readDocument(docId),
    typed: typedAnswers(blocks, (id) => drafts.read(id)).length,
    blocks: answerElsewhere(doc) ? [] : blocks ?? [],
  };
}

export type SendButtonState = AnswerSource & { reader: ReaderDetail | null, sent: boolean, busy: boolean, sending: ReadonlySet<number>, gestures: number };

export function sendButton(state: SendButtonState): { label: string, disabled: boolean, hint: string, mine: boolean } {
  const { doc, blocks, reader, sent, busy, sending, gestures } = state;
  const answer = answerOf(state);
  const elsewhere = !!answerElsewhere(doc);
  const asks = !elsewhere && choicePanels(blocks).length > 0;
  const parts = sent ? '' : answerParts(answer);
  const label = tp(sent ? 'te.answer_add' : elsewhere ? 'te.answer_remark' : asks ? 'te.answer_mine' : 'te.answer_send');
  const typing = !!answer.draft.trim() || answer.typed > 0;
  const unsent = !reader || reader.unsent;
  const nothing = elsewhere ? !typing && !answer.remarks : !typing && !unsent;
  return {
    label: parts ? `${label} · ${parts}` : label,
    disabled: busy || sending.size > 0 || gestures > 0 || nothing,
    hint: sent || nothing ? '' : (!elsewhere && leftEmptyNote(blocks)) || tp('te.answer_back'),
    mine: !!answer.draft.trim(),
  };
}
