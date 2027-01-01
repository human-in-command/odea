
import { clear, h } from '../core/core.ts';
import { registerPoll } from '../core/poll.ts';
import { ACCEPT, readableSize, SIZE_MAX } from '../attachments/attachments-pure.ts';
import { cutLesMedia } from '../attachments/attachments-media.ts';
import { blockChoices, isHeader, fileable, readOnlyCause, readOnlyReason } from './decks-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { choicesElsewhere } from './decks-answer-pure.ts';
import { REREAD_MS, BUREAU_WIDTH, ic, localStorage } from './decks-screen-shared.ts';

export type DeckBlock = import('./decks-blocks-pure.ts').DeckBlock;
export type DeckRemark = import('./decks-remarks-pure.ts').DeckRemark;
export type Anchor = import('./decks-anchors-pure.ts').Anchor;
export type DeckDrafts = ReturnType<typeof import('./decks-pure.ts').drafts> & { type: (id: number, v: unknown) => void };
export type DeckWords = ReturnType<typeof import('../documents/documents-pure.ts').wordsOf>;

export type Reply<R extends keyof import('../../../tests/front/types/api.generated').Routes> = import('../../../tests/front/types/api.generated').Routes[R];

export type DeckDetail = Reply<'GET /api/v3/ui/threads/{thread_id}/decks/{document_id}'>;

export type DeckDoc = { [K in keyof DeckDetail]: DeckDetail[K] } & { seen_at?: string | null };

export type ScreenBlock = DeckBlock & { owner?: DeckDetail['owner'] };

export type FocusRequest = { f: string, repli?: string, defiler?: boolean };

export type PassageSelection = import('./decks-screen-shared.ts').PassageSelection;
export type ScreenRemark = import('./decks-screen-shared.ts').ScreenRemark;

/** Where the document is in the human's list. */
export type HumanLine = { state?: string, comment?: string | null, filed_at?: string | null };

export type ListedDocument = NonNullable<Reply<'GET /api/v3/ui/documents'>['items']>[number];

export type ChoiceHolder = import('./decks-choices-pure.ts').ChoiceHolder;

export type Failure = Error & { status?: number, body?: { error?: string, why?: string, state?: string, block?: DeckBlock | null } | null };

export type ServerBlock = Reply<'GET /api/v3/threads/{thread_id}/blocks/{block_id}'>;

export type DeckState = {
   doc: DeckDoc | null, blocks: ScreenBlock[], filter: string, archives: boolean,
   current: number | null, lastChosen: number | null, later: Set<number>,
   notes: Map<number, string>, sending: Set<number>, sig: string, mode: 'bureau' | 'mobile',
   sectionHeader: number | null, unmounted: boolean, sheetOpen: boolean, answersOpen: boolean, menu: boolean, remarksSig: string,
   composerSig: string, listCount: number, atEnd: boolean, focus: FocusRequest | null, leaveOpen: boolean,
   target: number | null, remarks: ScreenRemark[], remarksError: unknown, helpOpen: boolean, lastRead: unknown,
   replies: Set<number>, windowOpen: boolean, dragged: { id: number, section: boolean } | null,
   sinceFeedback: boolean | null, openRemarks: Set<number>,
   marginThreads: unknown[], passage: unknown, newPassage: unknown, selection: PassageSelection | null,
   sheetView: string, cardPassage: PassageSelection | null, reply: unknown,
   replyTexts: Map<unknown, unknown>, titles: unknown[], readTitle: unknown, unfolded: Set<unknown>,
   human: HumanLine | null, humanAt: number, list: ListedDocument[] | null,
   next: ListedDocument | null, busy: boolean, archiveAsked: boolean, forcedMode: string | null,
   boardColumnCount: number | null, imgSize: 's' | 'm' | 'l', hideDiff: boolean,
   reader: import('./decks-answer-pure.ts').ReaderDetail | null, gestures: number, gestureMark: number, mustReread: boolean,
   sendReply: unknown, openInputs: Set<number>, modalBlock: number | null,
   run: import('./decks-gestures-pure.ts').SendRun | null, listing: import('./decks-gestures-pure.ts').Listing | null,
   typedAnchors: Map<number, unknown>,
   oneAtATime: boolean,
   selectedRound: number | null, heldRound: number | null, toldRound: number | null, latestRound: number,
   seenAt?: string, visitedRound: number,
 };

export type DeckLocal = {
   threadState: string | null, actionsSig: string, tracking: number, upToTargeted: number,
 };

// Cast needed: server writes null where DeckBlock omits optional fields.
export const screenBlock = (b: ServerBlock): ScreenBlock => ((b as unknown) as ScreenBlock);

export const choiceHolder = (b: ScreenBlock | null | undefined): ChoiceHolder => (b as ChoiceHolder);

function keptImageSize(): 's' | 'm' | 'l' {
  try {
    const s = localStorage()?.getItem('odea.deck.imgSize');
    return (s === 's' || s === 'm' || s === 'l') ? s : 'm';
  } catch (e) { return 'm'; }
}

export const ONE_AT_A_TIME_KEY = 'odea.deck.one';

function keptOneAtATime(): boolean {
  try { return localStorage()?.getItem(ONE_AT_A_TIME_KEY) === '1'; } catch (e) { return false; }
}

export function createWorkState(): DeckState {
  return {
    doc: null, blocks: [], filter: 'tout', archives: false, current: null, lastChosen: null, later: new Set(),
    typedAnchors: new Map(), notes: new Map(), sending: new Set(), sig: '', mode: innerWidth >= BUREAU_WIDTH ? 'bureau' : 'mobile', sectionHeader: null,
    unmounted: false, sheetOpen: false, answersOpen: false, menu: false, remarksSig: '', composerSig: '', listCount: 0, atEnd: false, focus: null, leaveOpen: false,
    target: null, remarks: [], remarksError: null, helpOpen: false, lastRead: null, replies: new Set(), windowOpen: false, dragged: null,
    sinceFeedback: null,
    openRemarks: new Set(),
    marginThreads: [], passage: null, newPassage: null, selection: null, sheetView: 'tout',
    cardPassage: null, reply: null, replyTexts: new Map(), titles: [], readTitle: null, unfolded: new Set(),
    human: null, humanAt: 0, list: null, next: null, busy: false, archiveAsked: false,
    forcedMode: null, boardColumnCount: null, imgSize: keptImageSize(), hideDiff: true, reader: null, gestures: 0, gestureMark: 0, mustReread: false, sendReply: null, openInputs: new Set(), modalBlock: null, run: null, listing: null,
    oneAtATime: keptOneAtATime(),
    selectedRound: null, heldRound: null, toldRound: null, latestRound: 1, visitedRound: 0,
  };
}

export function createWorkGuards(state: DeckState, local: DeckLocal) {
  const openThread = () => local.threadState === 'open';
  const isPastRound = () => state.selectedRound !== null && state.latestRound > 1 && state.selectedRound < state.latestRound;
  const canWrite = () => openThread() && !(state.doc && state.doc.archived_at) && !isPastRound();
  const readOnlyCauseFor = (b: ScreenBlock | null = null) => readOnlyCause({
    threadState: local.threadState || 'closed', doc: state.doc, isPastRound: isPastRound(), block: b,
  });
  const readOnlyReasonFor = (b: ScreenBlock | null = null) => readOnlyReason({
    threadState: local.threadState || 'closed', doc: state.doc, isPastRound: isPastRound(), block: b, selectedRound: state.selectedRound,
  });
  const canFile = () => canWrite() && fileable(state.doc);
  const canCorrect = (b: ScreenBlock) => canWrite() && !choicesElsewhere(state.doc) && !b.archived;
  const decidable = (b: ScreenBlock | null | undefined) => !!b && !isHeader(b) && blockChoices(choiceHolder(b)).length > 0;
  return { openThread, isPastRound, canWrite, readOnlyCauseFor, readOnlyReasonFor, canFile, canCorrect, decidable };
}

export function buildWorkDom(hostName: HTMLElement, state: DeckState, withoutBack: boolean, bar: HTMLElement | null, topControls: { backB: HTMLElement, onTitle: HTMLElement, title: HTMLElement, sizeBar: HTMLElement, bDiff: HTMLElement, bOne: HTMLElement, docActions: HTMLElement, corner: HTMLElement }, domActions: { onTogglePin: () => void }) {
  const { backB, onTitle, title, sizeBar, bDiff, bOne, docActions, corner } = topControls;
  const pinB = h('button', { class: 'trv-pin-b', type: 'button', hidden: true });
  pinB.addEventListener('click', () => domActions.onTogglePin());
  const top = (withoutBack && bar) ? null : h('div', { class: 'trv-top' }, withoutBack ? null : backB,
    h('div', { class: 'trv-top-t' }, onTitle, title), sizeBar, bDiff, bOne, pinB, docActions, corner);
  if (withoutBack && bar) {
    bar.replaceChildren(sizeBar, bDiff, bOne, pinB, docActions, corner);
    bar.dataset.mode = state.mode;
  }
  hostName.dataset.imgSize = state.imgSize;

  const left = h('aside', { class: 'trv-left', 'aria-label': tp('te.left_aria') });
  const center = h('main', { class: 'trv-center', 'aria-label': tp('te.blocks_aria') });
  const veil = h('div', { class: 'trv-veil', hidden: true, 'aria-hidden': 'true' },
    h('div', { class: 'trv-veil-c' }, ic('ajout'), h('b', { text: tp('te.drop_title') }),
      h('span', { text: tp('te.drop_sub', { max: readableSize(SIZE_MAX) }) })));
  const frameCenter = h('div', { class: 'trv-center-frame' }, center, veil);
  const entry = h('input', { type: 'file', accept: ACCEPT, multiple: true, hidden: true });
  const tray = h('section', { class: 'trv-repo', 'aria-label': tp('te.tray_aria'), hidden: true });
  const right = h('aside', { class: 'trv-right', 'aria-label': tp('te.disc_aria'), hidden: true });
  const headRem = h('div', { class: 'trv-rem-head' });
  const listRem = h('div', { class: 'trv-rem-list', 'aria-live': 'polite' });
  const composition = h('div', { class: 'trv-composition' });
  right.append(headRem, listRem, composition);
  const cardFlow = h('button', { class: 'trv-flow trv-flow-fixed', type: 'button', hidden: true, title: tp('te.comment_passage_tip') },
    ic('commenter'), h('span', { text: tp('tm.comment_btn') }), h('kbd', { text: 'C' }));
  const selQ = h('div', { class: 'trv-msel-q' });
  const bSel = h('button', { class: 'btn primary trv-msel-b', type: 'button' }, ic('commenter'), h('span', { text: tp('tm.comment_btn') }));
  const selBar = h('div', { class: 'trv-msel', hidden: true }, selQ, bSel);

  const mProg = h('div', { class: 'trv-m-prog' });
  const filterM = h('div', { class: 'trv-m-filter', hidden: true });
  const mSec = h('div', { class: 'trv-m-sec' });
  const mSom = h('nav', { class: 'trv-msum', 'aria-label': tp('te.in_this_doc'), hidden: true });
  const stack = h('div', { class: 'trv-stack' });
  const actionsM = h('div', { class: 'trv-actions' });
  const sheet = h('div', { class: 'trv-sheet', role: 'dialog', 'aria-label': tp('te.disc_aria'), hidden: true });
  const body = h('div', { class: 'trv-body' }, left, frameCenter, right);
  const mobile = h('div', { class: 'trv-mobile' }, mProg, filterM, mSom, mSec, stack, actionsM);
  const lineState = h('div', { class: 'trv-state faint', role: 'status' }, tp('common.loading'));
  const docBanner = h('div', { class: 'doc-archive-host' });
  const roundTabsEl = h('div', { class: 'trv-rounds', role: 'group', 'aria-label': tp('te.rounds_aria'), hidden: true });
  const answerEl = h('section', { class: 'trv-answer', 'aria-label': tp('te.answer_aria'), hidden: true });
  const visitLine = h('p', { class: 'trv-whats-new', role: 'status', hidden: true });
  const backLine = h('div', { class: 'trv-since', role: 'status', hidden: true });
  const box = h('div', { class: 'trv-leave', hidden: true });
  const win = h('div', { class: 'trv-leave trv-fen', hidden: true });
  const bModal = h('div', { class: 'trv-bmodal-backdrop', role: 'dialog', 'aria-modal': 'true', hidden: true });
  const signal = h('div', { class: 'trv-signal', role: 'status', hidden: true });
  clear(hostName).append(...[top, visitLine, docBanner, roundTabsEl, lineState, signal, backLine, h('div', { class: 'trv-main' }, body, mobile, answerEl), sheet, box, win, bModal, cardFlow, entry].filter(Boolean));
  hostName.classList.add('trv');

  return {
    pinB, left, center, veil, frameCenter, entry, tray, right, headRem, listRem, composition,
    cardFlow, selQ, bSel, selBar,
    mProg, filterM, mSec, mSom, stack, actionsM, sheet, lineState, docBanner, roundTabsEl, answerEl,
    visitLine, backLine, box, win, bModal, signal,
  };
}

export function bindSelectionBar(dom: { bSel: HTMLElement }, state: DeckState, actions: { showBar: (selection: PassageSelection | null) => void, commentPassage: (selection: PassageSelection) => void }) {
  const { bSel } = dom;
  const { showBar, commentPassage } = actions;
  bSel.addEventListener('mousedown', (ev) => ev.preventDefault());
  bSel.addEventListener('click', () => {
    const sel = state.selection;
    showBar(null);
    if (sel) commentPassage(sel);
  });
}

export type SessionParts = {
   setMode: (mode: DeckState['mode']) => void, placeTray: () => void, resize: () => void,
   updateHelp: () => void, setBanner: () => void, read: () => Promise<boolean>,
   updateNext: () => Promise<void>,
   takeKey: (ev: KeyboardEvent) => boolean, onBackGesture: (ev: PopStateEvent) => void,
   stopUpload: () => void, destroyTop: () => void,
   destroySheet: () => void, closeWindow: (restoreFocus?: boolean) => void,
   closeBlockModal: (restoreFocus?: boolean) => void, closeLeave: (restoreFocus?: boolean) => void,
   stopCardPassages: () => void,
 };

export function startWorkSession(hostName: HTMLElement, state: DeckState, bar: HTMLElement | null, deps: SessionParts) {
  const {
    setMode, placeTray, resize, updateHelp, setBanner, read, updateNext, takeKey,
    onBackGesture, stopUpload, destroyTop, destroySheet,
    closeWindow, closeBlockModal, closeLeave, stopCardPassages,
  } = deps;
  setMode(state.mode);
  placeTray();
  addEventListener('resize', resize);
  updateHelp();
  setBanner();
  read().then(updateNext);
  // Defer poll rereads while user holds a text selection (capped at 5 skips / 40s).
  const progressInSelection = () => {
    const s = getSelection();
    const n = s && !s.isCollapsed && s.anchorNode;
    const el = ((n && (n.nodeType === 1 ? n : n.parentElement)) as Element|null);
    return !!(el && el.closest('.doc-body') && hostName.contains(el));
  };
  let skipped = 0;
  const stopPoll = registerPoll('decks', () => {
    if (state.sending.size) return;
    if (progressInSelection() && skipped < 5) { skipped += 1; return; }
    skipped = 0;
    read();
  }, { intervalMs: REREAD_MS, sse: 'slow', respectHidden: true });

  return {
    onKey: takeKey,
    demonter() {
      state.unmounted = true;
      window.removeEventListener('popstate', onBackGesture, true);
      stopPoll();
      stopUpload();
      removeEventListener('resize', resize);
      destroyTop();
      destroySheet();
      closeWindow(false);
      closeBlockModal(false);
      closeLeave(false);
      stopCardPassages();
      cutLesMedia(hostName);
      if (bar) { bar.replaceChildren(); delete bar.dataset.mode; }
      hostName.remove();
    },
  };
}
