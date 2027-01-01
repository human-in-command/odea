import { anchorToSend, choicesElsewhere, passageLeft, typedAnswers } from './decks-answer-pure.ts';
import { conflict, mergeBlockUpdate, mergeConflict, replaceBlock } from './decks-merge-pure.ts';
import { blockChoices, clickStatus } from './decks-choices-pure.ts';
import { sendClears } from './decks-review-pure.ts';
import { toldNewer } from './decks-version-pure.ts';
import { roundAfterGesture } from './decks-round-pure.ts';
import { archivedDocumentMessage } from '../documents/documents-paths-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';

export type DeckBlock = import('./decks-blocks-pure.ts').DeckBlock;
export type Anchor = import('./decks-anchors-pure.ts').Anchor;
export type ListAction = 'file' | 'unfile' | 'new';
export type SendStage = 'panels' | 'document' | 'feedback';
export type SendRun = { stage: SendStage, panels: import('./decks-answer-pure.ts').TypedText[], sentDocument: string };
export type Listing = { action: ListAction, thenClose: boolean };

export type GestureDoc = import('../documents/documents-names-pure.ts').DocLine & import('./decks-round-pure.ts').RoundDoc;

export type GestureState = {
  doc: GestureDoc | null, blocks: DeckBlock[], busy: boolean, sending: Set<number>, later: Set<number>, notes: Map<number, string>,
  run: SendRun | null, listing: Listing | null, sendReply: unknown, menu: boolean, sig: string,
  selectedRound: number | null, heldRound: number | null, toldRound?: number | null,
  cardPassage: { block: number, anchor?: Anchor } | null, typedAnchors: Map<number, unknown>,
};

export type DraftReader = { read(id: number): string, readDocument(): string };

export type Refusal = Error & { status?: number, body?: { error?: string, why?: string, block?: DeckBlock | null } | null };

export type GestureEvent =
  | { type: 'send_pressed', drafts: DraftReader }
  | { type: 'panel_remark_confirmed', drafts: DraftReader }
  | { type: 'document_remark_confirmed', drafts: DraftReader }
  | { type: 'feedback_confirmed', reply: { already_sent?: boolean } | null }
  | { type: 'send_refused', refusal: Refusal }
  | { type: 'file_pressed', unsent: boolean }
  | { type: 'list_pressed', action: ListAction, thenClose?: boolean }
  | { type: 'list_confirmed', newer: boolean }
  | { type: 'list_refused', refusal: Refusal }
  | { type: 'choice_pressed', block: number, clicked: string, canWrite: boolean }
  | { type: 'choice_confirmed', block: number, status: string, updated: DeckBlock | null }
  | { type: 'choice_refused', block: number, refusal: Refusal, nameIt: (who: unknown) => string, words: Parameters<typeof archivedDocumentMessage>[1] }
  | { type: 'remark_noted', block: number, text: string, anchor: Anchor | null }
  | { type: 'note_confirmed', block: number, text: string, draft: string };

export type GestureEffect =
  | { type: 'post_panel_remark', block: number, text: string, anchor: Anchor | null }
  | { type: 'post_document_remark', text: string }
  | { type: 'post_feedback', round: number | undefined, told?: number }
  | { type: 'post_list', action: ListAction, round: number | undefined }
  | { type: 'post_status', block: number, status: string, version: number | undefined, round: number | undefined }
  | { type: 'post_note', block: number, text: string, anchor: Anchor | null }
  | { type: 'clear_panel_draft', block: number }
  | { type: 'clear_document_draft' }
  | { type: 'ask_file_anyway', elsewhere: boolean }
  | { type: 'redraw' }
  | { type: 'show_refusal', refusal: Refusal, panel: number | null }
  | { type: 'close' }
  | { type: 'notice', key: 'te.notice_sent' | 'te.notice_already_sent' }
  | { type: 'draw_menu' }
  | { type: 'mark_listed', change: { state: 'filed' | 'new' | 'open', comment?: 'read' } }
  | { type: 'refresh_next' }
  | { type: 'read_deck' };

export type GestureStep = { state: GestureState, effects: GestureEffect[] };

const same = (state: GestureState): GestureStep => ({ state, effects: [] });

function without<T>(set: Set<T>, item: T): Set<T> { const next = new Set(set); next.delete(item); return next; }

function nextSend(state: GestureState, run: SendRun, drafts: DraftReader, before: GestureEffect[]): GestureStep {
  const [panel] = run.panels;
  if (run.stage === 'panels' && panel) {
    const anchor = anchorToSend(state.cardPassage, panel.id, state.typedAnchors.get(panel.id)) as Anchor | null;
    return { state: { ...state, run }, effects: [...before, { type: 'post_panel_remark', block: panel.id, text: panel.text, anchor }] };
  }
  const text = run.stage === 'feedback' ? '' : drafts.readDocument().trim();
  if (text) return { state: { ...state, run: { ...run, stage: 'document', sentDocument: text } }, effects: [...before, { type: 'post_document_remark', text }] };
  const told = state.toldRound ? { told: state.toldRound } : {};
  return { state: { ...state, run: { ...run, stage: 'feedback' } }, effects: [...before, { type: 'post_feedback', round: state.doc?.round, ...told }] };
}

function sendStep(state: GestureState, event: Extract<GestureEvent, { type: 'send_pressed' | 'panel_remark_confirmed' | 'document_remark_confirmed' }>): GestureStep {
  if (event.type === 'send_pressed') {
    if (state.busy || state.sending.size) return same(state);
    const panels = typedAnswers(state.blocks, (id) => event.drafts.read(id));
    return nextSend({ ...state, busy: true }, { stage: 'panels', panels, sentDocument: '' }, event.drafts, []);
  }
  const run = state.run;
  if (!run) return same(state);
  if (event.type === 'panel_remark_confirmed') {
    const [panel, ...panels] = run.panels;
    if (!panel) return same(state);
    const cleared: GestureEffect[] = event.drafts.read(panel.id).trim() === panel.text ? [{ type: 'clear_panel_draft', block: panel.id }] : [];
    const cardPassage = passageLeft(state.cardPassage, panel.id);
    return nextSend({ ...state, cardPassage }, { ...run, panels }, event.drafts, cleared);
  }
  const cleared: GestureEffect[] = event.drafts.readDocument().trim() === run.sentDocument ? [{ type: 'clear_document_draft' }] : [];
  return nextSend(state, { ...run, stage: 'feedback' }, event.drafts, cleared);
}

function sendOutcome(state: GestureState, event: Extract<GestureEvent, { type: 'feedback_confirmed' | 'send_refused' }>): GestureStep {
  const run = state.run;
  if (!run) return same(state);
  const idle = { ...state, busy: false, run: null };
  if (event.type === 'send_refused') {
    const held = { doc: state.doc, sig: state.sig, selectedRound: null, heldRound: state.heldRound, toldRound: null };
    if (toldNewer(held, event.refusal)) return { state: { ...idle, heldRound: held.heldRound, toldRound: held.toldRound }, effects: [{ type: 'redraw' }, { type: 'read_deck' }] };
    const panel = run.stage === 'panels' && run.panels[0] ? run.panels[0].id : null;
    return { state: idle, effects: [{ type: 'redraw' }, { type: 'show_refusal', refusal: event.refusal, panel }] };
  }
  const doc = state.doc ? roundAfterGesture(state.doc) as GestureDoc : null;
  const answered = { ...idle, sendReply: event.reply, doc };
  if (choicesElsewhere(doc)) return { state: answered, effects: [{ type: 'redraw' }] };
  return { state: answered, effects: [{ type: 'close' }, { type: 'notice', key: event.reply?.already_sent ? 'te.notice_already_sent' : 'te.notice_sent' }] };
}

function listStep(state: GestureState, event: Extract<GestureEvent, { type: 'file_pressed' | 'list_pressed' | 'list_confirmed' | 'list_refused' }>): GestureStep {
  if (event.type === 'file_pressed') {
    if (event.unsent) return { state, effects: [{ type: 'ask_file_anyway', elsewhere: choicesElsewhere(state.doc) }] };
    return listStep(state, { type: 'list_pressed', action: 'file', thenClose: true });
  }
  if (event.type === 'list_pressed') {
    if (state.busy) return same(state);
    const listing = { action: event.action, thenClose: !!event.thenClose };
    return { state: { ...state, busy: true, listing }, effects: [{ type: 'post_list', action: event.action, round: state.doc?.round }] };
  }
  const listing = state.listing;
  if (!listing) return same(state);
  const idle = { ...state, busy: false, listing: null };
  if (event.type === 'list_refused') return { state: idle, effects: [{ type: 'show_refusal', refusal: event.refusal, panel: null }] };
  if (event.newer) return { state: { ...idle, selectedRound: null, heldRound: null, doc: null, sig: '' }, effects: [{ type: 'read_deck' }] };
  const change = listing.action === 'file' ? { state: 'filed' as const, comment: 'read' as const }
    : { state: listing.action === 'new' ? 'new' as const : 'open' as const };
  const effects: GestureEffect[] = [{ type: 'draw_menu' }, { type: 'mark_listed', change }];
  if (listing.action === 'file') effects.push({ type: 'refresh_next' });
  if (listing.thenClose) effects.push({ type: 'close' });
  return { state: { ...idle, menu: false }, effects };
}

function choiceRefusal(state: GestureState, event: Extract<GestureEvent, { type: 'choice_refused' }>): GestureStep {
  const { block, refusal } = event;
  const known = state.blocks.find((b) => b.id === block);
  const stale = conflict(refusal, event.nameIt, blockChoices(refusal.body?.block));
  const sending = without(state.sending, block);
  const notes = new Map(state.notes);
  if (stale) {
    notes.set(block, stale.message);
    const blocks = replaceBlock(state.blocks, mergeConflict(known, stale.block));
    return { state: { ...state, sending, notes, blocks }, effects: [{ type: 'redraw' }, { type: 'read_deck' }] };
  }
  const archived = archivedDocumentMessage(refusal, event.words);
  const invalid = refusal.body?.error === 'invalid_field';
  notes.set(block, archived || (invalid && tp('te.status_failed')) || refusal.body?.why || refusal.message || tp('te.status_failed'));
  return { state: { ...state, sending, notes }, effects: archived ? [{ type: 'read_deck' }, { type: 'redraw' }] : [{ type: 'redraw' }] };
}

function choiceStep(state: GestureState, event: Extract<GestureEvent, { type: 'choice_pressed' | 'choice_confirmed' }>): GestureStep {
  const known = state.blocks.find((b) => b.id === event.block);
  if (event.type === 'choice_confirmed') {
    const blocks = event.updated ? replaceBlock(state.blocks, mergeBlockUpdate(known, event.updated)) : state.blocks;
    return { state: { ...state, blocks, later: without(state.later, event.block), sending: without(state.sending, event.block) }, effects: [{ type: 'redraw' }] };
  }
  if (!known || known.archived || !event.canWrite || choicesElsewhere(state.doc) || state.sending.has(event.block)) return same(state);
  const status = clickStatus(known.status, event.clicked);
  if (!status) return same(state);
  const notes = new Map(state.notes);
  notes.delete(event.block);
  const sending = new Set(state.sending).add(event.block);
  return { state: { ...state, sending, notes }, effects: [{ type: 'redraw' }, { type: 'post_status', block: event.block, status, version: known.version, round: state.doc?.round }] };
}

export function deckStep(state: GestureState, event: GestureEvent): GestureStep {
  switch (event.type) {
    case 'send_pressed':
    case 'panel_remark_confirmed':
    case 'document_remark_confirmed':
      return sendStep(state, event);
    case 'feedback_confirmed':
    case 'send_refused':
      return sendOutcome(state, event);
    case 'file_pressed':
    case 'list_pressed':
    case 'list_confirmed':
    case 'list_refused':
      return listStep(state, event);
    case 'choice_pressed':
    case 'choice_confirmed':
      return choiceStep(state, event);
    case 'choice_refused':
      return choiceRefusal(state, event);
    case 'remark_noted': {
      const text = event.text.trim();
      return { state, effects: text ? [{ type: 'post_note', block: event.block, text, anchor: event.anchor }] : [] };
    }
    case 'note_confirmed':
      return { state, effects: sendClears(event.text, event.draft) ? [{ type: 'clear_panel_draft', block: event.block }] : [] };
  }
}

export function applyGesture(state: object, event: GestureEvent): GestureEffect[] {
  const step = deckStep(state as GestureState, event);
  Object.assign(state, step.state);
  return step.effects;
}
