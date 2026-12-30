
import { api, clear, errorBox, h, navigate, textNotice } from '../core/core.ts';
import { formatApiError } from '../core/core-pure.ts';
import { openDialog } from '../core/dialog.ts';
import { pinIcon } from '../attachments/attachments.ts';
import { pageCategory, archivePath, audiencePath, pinPath, detachPath, listPath, archivedDocumentMessage, nextInList } from '../documents/documents-pure.ts';
import { recordPinDocument, recordStateDocument } from '../documents/documents-rail-store.ts';
import { layerPath } from '../documents/documents-screen-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { documentFeedbackPath } from './decks-pure.ts';
import { roundAfterGesture } from './decks-round-pure.ts';
import { anchorToSend, choicesElsewhere, passageLeft, readerGesture, sendDeckAnswer } from './decks-answer-pure.ts';
import { ic, shortName } from './decks-screen-shared.ts';
import { onVersion } from './decks-version-pure.ts';
import { isInPreparation } from './decks-progress-pure.ts';

export type DeckState = import('./decks-screen-work.ts').DeckState;
export type DeckLocal = import('./decks-screen-work.ts').DeckLocal;
export type DeckDrafts = import('./decks-screen-work.ts').DeckDrafts;
export type DeckWords = import('./decks-screen-work.ts').DeckWords;
export type DeckDoc = import('./decks-screen-work.ts').DeckDoc;
export type Failure = import('./decks-screen-work.ts').Failure;
export type HumanLine = import('./decks-screen-work.ts').HumanLine;
export type ListedDocument = import('./decks-screen-work.ts').ListedDocument;
export type DeckLifecycle = import('../../../tests/front/types/api.generated.js').Apiv3DeckLifecycleResponse;
export type DeckWrite = import('../../../tests/front/types/api.generated.js').Apiv3DeckResponse;
export type SendReply = import('../../../tests/front/types/api.generated.js').ContentDeckFeedbackActionResponse;
export type Reply<R extends keyof import('../../../tests/front/types/api.generated').Routes> = import('../../../tests/front/types/api.generated').Routes[R];

function showConfirmDialog(box: HTMLElement, question: string, hint: string, yes: HTMLButtonElement, onConfirm: () => void) {
  const no = h('button', { class: 'btn', type: 'button', text: tp('common.cancel') });
  const panel = h('div', { class: 'trv-leave-c' },
    h('p', { class: 'trv-leave-q', id: 'trv-arch-q', text: question }),
    h('p', { class: 'faint', text: hint }),
    h('div', { class: 'trv-leave-b' }, no, yes));
  clear(box).append(panel);
  const dlg = openDialog({
    panelEl: panel,
    backdropEl: box,
    role: 'alertdialog',
    modal: true,
    labelledBy: 'trv-arch-q',
    initialFocus: no,
    closeOnBackdrop: false,
    onClose: () => { clear(box); },
  });
  no.addEventListener('click', () => dlg.close({ restoreFocus: true }));
  yes.addEventListener('click', () => { dlg.close({ restoreFocus: false }); onConfirm(); });
}

// Cast needed: server sends null where RoundDoc omits pending_remark_ids.
const roundDoc = (d: DeckDoc | null) => ((d as unknown) as import('./decks-round-pure.ts').RoundDoc | null);

export type ActionsContext = {
   tid: number, docId: number, state: DeckState, back: () => void, read: () => Promise<boolean>,
   words: () => DeckWords, lineState: HTMLElement, setBanner: () => void, signalDoc: () => void,
   draw: (force?: boolean) => void, drawMenu: () => void, local: DeckLocal, brs: DeckDrafts,
   sendRemark: (block: number | null, anchor: null, body: string) => Promise<unknown>,
   box: HTMLElement, canWrite: () => boolean,
   pinB: HTMLElement, docActions: HTMLElement,
 };

/** The action bar, redrawn by the actions. */
export type LinkedContext = ActionsContext & { drawActions: () => void, actionError: (e: unknown) => void };

function createDocumentActions({ tid, docId, state, back, read, words, lineState, setBanner, signalDoc, draw, drawMenu, drawActions }: ActionsContext & { drawActions: () => void }) {
  async function detachAction(targetTid: number | null = null) {
    try {
      const body = targetTid ? { target_thread_id: targetTid } : {};
      await api('POST', detachPath(tid, docId), body);
      if (state.unmounted) return;
      state.menu = false;
      if (!targetTid || targetTid === tid) {
        if (typeof back === 'function') back();
        else navigate(`/threads/${tid}`);
        return;
      }
      state.sig = '';
      read();
    } catch (e) {
      actionError((e as Failure));
    }
  }

  function actionError(e: unknown) {
    const light = archivedDocumentMessage((e as Failure), words());
    lineState.hidden = false;
    clear(lineState).appendChild(light
      ? h('div', { class: 'error-line', role: 'alert', text: light }) : errorBox(e));
  }

  async function archiveAction(action: 'archive' | 'restore') {
    try {
      const update: DeckLifecycle | DeckWrite = await readerGesture(state, read, () => api('POST', onVersion(archivePath(tid, 'travail', docId, action), state.doc?.round)));
      if (state.unmounted) return;
      // Preserve screen blocks when lifecycle/restore reply omits or empties blocks.
      if (update && update.id) state.doc = ({ ...state.doc, ...update, blocks: (update.blocks && update.blocks.length) ? update.blocks : (state.blocks as unknown) } as DeckDoc);
      state.menu = false;
      state.sig = '';
      setBanner();
      signalDoc();
      drawActions();
      draw(true);
    } catch (e) {
      actionError((e as Failure));
    }
  }

  async function togglePin() {
    if (state.busy || !state.doc || state.doc.archived_at) return;
    state.busy = true;
    const action = state.doc.pinned_at ? 'unpin' : 'pin';
    try {
      const update: DeckWrite = await api('POST', pinPath(tid, 'travail', docId, action));
      state.busy = false;
      if (state.unmounted) return;
      const pin = update && 'pinned_at' in update ? update.pinned_at : (action === 'pin' ? new Date().toISOString() : null);
      const byPin = update && 'pinned_by' in update ? update.pinned_by : null;
      state.doc = { ...state.doc, pinned_at: pin, pinned_by: byPin };
      recordPinDocument(tid, docId, pin, byPin);
      clear(lineState);
      lineState.hidden = true;
      signalDoc();
      drawActions();
      if (state.menu) drawMenu();
    } catch (e) {
      state.busy = false;
      if (!state.unmounted) actionError((e as Failure));
    }
  }

  return { detachAction, actionError, archiveAction, togglePin };
}

function createListActions({
  tid, docId, state, back, read, lineState, setBanner, signalDoc, drawMenu, box, words, drawActions, actionError, archiveAction,
}: LinkedContext & { archiveAction: (action: 'archive') => void }) {
  function setHuman(change: HumanLine) {
    const le = change.state === 'filed' ? new Date().toISOString() : null;
    state.human = { ...(state.human || {}), comment: null, filed_at: le, ...change };
    state.humanAt = Date.now();
    recordStateDocument(tid, docId, change);
    clear(lineState);
    lineState.hidden = true;
    setBanner();
    signalDoc();
    drawActions();
  }

  async function listAction(action: 'file' | 'unfile' | 'new') {
    if (state.busy) return false;
    state.busy = true;
    try {
      const done: { newer?: number[] } | undefined = await readerGesture(state, read, () => api('POST', onVersion(listPath(action), state.doc?.round), { ids: [docId] }));
      if (done?.newer?.length) {
        state.busy = false;
        state.selectedRound = null;
        state.heldRound = null;
        state.doc = null;
        state.sig = '';
        read();
        return false;
      }
    } catch (e) {
      state.busy = false;
      if (!state.unmounted) actionError((e as Failure));
      return false;
    }
    state.busy = false;
    if (state.unmounted) return false;
    state.menu = false;
    drawMenu();
    setHuman(action === 'file' ? { state: 'filed', comment: 'read' } : { state: action === 'new' ? 'new' : 'open' });
    if (action === 'file') updateNext();
    return true;
  }

  async function reclassify(audience: DeckDoc['audience']) {
    if (state.busy) return;
    state.busy = true;
    try {
      await readerGesture(state, read, () => api('POST', audiencePath(tid, docId), { audience }));
    } catch (e) {
      state.busy = false;
      if (!state.unmounted) actionError((e as Failure));
      return;
    }
    state.busy = false;
    if (state.unmounted) return;
    state.doc = { ...(state.doc as DeckDoc), audience };
    state.menu = false;
    drawMenu();
    recordStateDocument(tid, docId, { audience });
    signalDoc();
    drawActions();
    updateNext();
  }

  function readForMe(): Promise<ListedDocument[] | null> {
    return api('GET', '/api/v3/ui/documents?view=for_me&limit=200').then((r: Reply<'GET /api/v3/ui/documents'>) => (r && r.items) || [], () => null);
  }

  async function updateNext() {
    if (pageCategory(state.doc) !== 'pour_toi') return;
    const after = await readForMe();
    if (state.unmounted || !after) return;
    state.next = nextInList(state.list || after, after, `${tid}:${docId}`);
    state.list = after;
    drawActions();
  }

  function goNext() {
    const s = state.next;
    if (s) navigate(layerPath(s.thread_id, `t${s.id}`));
  }

  function confirmArchiver() {
    state.menu = false;
    drawMenu();
    showConfirmDialog(box, tp('te.arch_confirm_q', { ce: words().ce }), tp('te.arch_confirm_d'),
      (h('button', { class: 'btn danger', type: 'button', text: tp('docs.archive_all') }) as HTMLButtonElement),
      () => archiveAction('archive'));
  }

  return { setHuman, listAction, reclassify, updateNext, goNext, confirmArchiver };
}

function createExitActions({ tid, docId, state, back, read, draw, brs, sendRemark, actionError }: LinkedContext) {
  // Send never files the deck; read-only decks stay open since choices live elsewhere.
  async function sendPanelRemark(id: number, text: string, anchor: any = null) {
    try {
      await sendRemark(id, anchor, text);
      state.cardPassage = passageLeft(state.cardPassage, id);
    } catch (e) {
      const panel = state.blocks.find((b) => b.id === id);
      const why = formatApiError((e as Failure)).why;
      throw Object.assign(new Error(why), {
        body: { why: tp('te.answer_panel_refused', { panel: panel ? shortName(panel) : `#${id}`, why }) },
      });
    }
  }

  async function exitPast() {
    if (state.busy || state.sending.size) return;
    state.busy = true;
    let reply = (null as SendReply | null);
    try {
      await sendDeckAnswer({
        drafts: brs,
        documentId: docId,
        blocks: state.blocks,
        postPanelRemark: sendPanelRemark,
        anchorOf: (id: number) => anchorToSend(state.cardPassage, id, state.typedAnchors.get(id)),
        postRemark: (text) => sendRemark(null, null, text),
        postFeedback: async () => {
          reply = await readerGesture(state, read, () => api('POST', onVersion(documentFeedbackPath(tid, docId), state.doc?.round), { action: 'send' }));
        },
      });
    } catch (e) {
      state.busy = false;
      if (!state.unmounted) { draw(true); actionError((e as Failure)); }
      return;
    }
    state.busy = false;
    if (state.unmounted) return;
    state.sendReply = reply;
    if (state.doc) state.doc = (roundAfterGesture((roundDoc(state.doc) as import('./decks-round-pure.ts').RoundDoc)) as DeckDoc);
    if (choicesElsewhere(state.doc)) { draw(true); return; }
    back();
    textNotice(tp((reply as SendReply | null)?.already_sent ? 'te.notice_already_sent' : 'te.notice_sent'));
  }

  return exitPast;
}

function createActionBar({ state, local, pinB, docActions, drawMenu, canWrite, reclassify, listAction, goNext }: LinkedContext & {
   reclassify: (audience: DeckDoc['audience']) => void, listAction: (action: 'file') => void,
   goNext: () => void,
 }) {
  function drawActions() {
    const d = state.doc;
    const inPrep = isInPreparation(d);
    const cat = pageCategory(d);
    const filed = !!(state.human && state.human.state === 'filed');
    const tel = state.mode === 'mobile';
    const s = state.next;
    const open = local.threadState === 'open';
    const sig = [d ? 1 : 0, inPrep ? 1 : 0, d && d.archived_at ? 1 : 0, d && d.pinned_at ? 1 : 0, open ? 1 : 0, cat, filed ? 1 : 0, tel ? 1 : 0,
      s ? `${s.thread_id}:${s.id}` : '', canWrite() ? 1 : 0].join('|');
    if (sig === local.actionsSig) return;
    local.actionsSig = sig;
    if (inPrep) {
      pinB.hidden = true;
      docActions.replaceChildren();
      docActions.hidden = true;
      if (state.menu) drawMenu();
      return;
    }
    const out = ([] as HTMLElement[]);
    const button = (
      text: string, cssClass: string, help: string,
      run: () => void, icon: string = '',
    ) => {
      const b = h('button', { class: `btn${cssClass ? ` ${cssClass}` : ''}`, type: 'button', title: help },
        icon ? ic(icon) : null, h('span', { text: text }));
      b.addEventListener('click', run);
      return b;
    };
    const canPin = !!(d && !d.archived_at && open);
    pinB.hidden = !canPin;
    if (canPin) {
      const ep = !!d.pinned_at;
      pinB.classList.toggle('on', ep);
      pinB.setAttribute('aria-pressed', String(ep));
      pinB.title = ep ? tp('de.pin_on_tip') : tp('de.pin_off_tip');
      pinB.replaceChildren(pinIcon(ep, 13), h('span', { text: tp(ep ? 'rx.e_pin' : 'sec.mark_pin') }));
    }
    if (d && !d.archived_at) {
      if (cat === 'note' && !filed) {
        out.push(button(tp('dt.is_for_me'), '', tp('te.for_me_tip'),
          () => reclassify('human')));
      } else if (!canWrite() && !filed) {
        out.push(button(tp('docs.dismiss'), 'primary', tp('te.file_tip_short'), () => listAction('file'), 'ok'));
      }
    }
    if (s && cat === 'pour_toi' && (!tel || filed || (d && d.archived_at))) {
      out.push(button(tp('te.next_btn'), filed ? 'primary' : '', tp('te.next_tip', { titre: s.title }), goNext));
    }
    docActions.replaceChildren(...out);
    docActions.hidden = !out.length;
    if (state.menu) drawMenu();
  }

  return { drawActions };
}

export function createDeckActions({
  tid, docId, state, back, read, words, lineState, setBanner, signalDoc, draw, drawMenu, local, brs,
  sendRemark, box, canWrite, pinB, docActions,
}: ActionsContext) {
  const ctx = {
    tid, docId, state, back, read, words, lineState, setBanner, signalDoc, draw, drawMenu, local, brs,
    sendRemark, box, canWrite, pinB, docActions,
  };
  const drawActions = () => bar.drawActions();
  const { detachAction, actionError, archiveAction, togglePin } = createDocumentActions({ ...ctx, drawActions });
  const { listAction, reclassify, updateNext, goNext, confirmArchiver } = createListActions({ ...ctx, drawActions, actionError, archiveAction });
  const exitPast = createExitActions({ ...ctx, drawActions, actionError });
  // Filing without answering never drops or sends a reply by surprise.
  async function fileUnanswered(unsent: boolean) {
    if (!unsent) { if (await listAction('file')) back(); return; }
    showConfirmDialog(box, tp('te.file_unsent_q'), tp('te.file_unsent_d'),
      (h('button', { class: 'btn primary sends-agent', type: 'button', text: tp(choicesElsewhere(state.doc) ? 'te.answer_remark' : 'te.answer_mine') }) as HTMLButtonElement),
      () => { exitPast(); });
  }
  const bar = createActionBar({ ...ctx, drawActions, actionError, reclassify, listAction, goNext });
  return { detachAction, actionError, archiveAction, togglePin, listAction, fileUnanswered, exitPast, reclassify, updateNext, goNext, confirmArchiver, drawActions };
}
