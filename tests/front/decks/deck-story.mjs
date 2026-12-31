import { drafts as draftStore } from '../../../web/js/decks/decks-review-pure.ts';
import { createGestures, draftPorts, noteRemark } from '../../../web/js/decks/decks-gestures-run-pure.ts';
import { remarkPath } from '../../../web/js/decks/decks-merge-pure.ts';
import { sendButton } from '../../../web/js/decks/decks-answer-pure.ts';
import { memoryStorage, simulatedServer } from '../gesture-story.mjs';

export const TID = 42;
export const DOC = 5;

const CHOICES = [{ key: 'kept', label: 'Keep it' }, { key: 'to_redo', label: 'Redo it', resume: true }];
export const panel = (id, extra = {}) => ({ id, type: 'text', content: 'A', status: 'to_review', version: 1, choices: CHOICES, ...extra });
export const image = (id, on) => ({ id, type: 'attachment', panel: on, content: '' });

export function deckStory({ blocks = [panel(1), panel(2)], doc = {}, storage = memoryStorage() } = {}) {
  const server = simulatedServer();
  const seen = [];
  const brs = draftStore(storage);
  const state = {
    doc: { id: DOC, nature: 'decide', state: 'ready', round: 1, pending_remarks: 0, pending_remark_ids: [], ...doc },
    blocks, busy: false, sending: new Set(), later: new Set(), notes: new Map(), run: null, listing: null,
    sendReply: null, menu: false, sig: 'read', selectedRound: null, heldRound: null, cardPassage: null, typedAnchors: new Map(),
  };
  const remark = (block, anchor, text) => server.answer({ path: remarkPath(TID, DOC, block), body: anchor ? { body: text, anchor } : { body: text } });
  const gesture = createGestures({
    state, tid: TID, docId: DOC,
    ports: {
      post: (path, body) => server.answer({ path, body }),
      remark,
      drafts: draftPorts(brs, DOC),
      show: (effect) => seen.push(effect),
      choiceNames: () => ({ nameIt: () => 'Alice', words: undefined }),
    },
  });

  return {
    state, server, brs, storage,
    type: (block, text) => brs.keep(block, text),
    typeOnDeck: (text) => brs.keepDocument(DOC, text),
    note: (block, anchor = null) => noteRemark({ state, docId: DOC, brs, remark }, block, brs.read(block), anchor),
    choose: (block, clicked) => gesture({ type: 'choice_pressed', block, clicked, canWrite: true }),
    send: () => gesture({ type: 'send_pressed', drafts: draftPorts(brs, DOC) }),
    file: (unsent = false) => gesture({ type: 'file_pressed', unsent }),
    button: () => sendButton({
      doc: state.doc, blocks: state.blocks, drafts: brs, docId: DOC, reader: { state: 'to_answer', unsent: false },
      sent: false, busy: state.busy, sending: state.sending, gestures: 0,
    }),
    calls: () => server.take().map(({ path, body }) => [path.replace(`/api/v3/ui/threads/${TID}/`, ''), body]),
    seen: () => seen.splice(0).map((effect) => effect.type),
    effects: () => seen.splice(0),
  };
}
