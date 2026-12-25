/*
 * Odea v2 — the user's interface, decks-screen-actions.js:
 * the actions of a document in the deck screen: detach, archive, pin, the human's own list and what they do with it (past version, reclassify, next in the list), and the action bar.
 *
 * Native ES module, no build tool; entry point and loading rules: decks-screen.js.
 */

import { api, clear, errorBox, h, navigate } from '../core/core.js';
import { formatApiError } from '../core/core-pure.js';
import { openDialog } from '../core/dialog.js';
import { pageCategory, archivePath, audiencePath, pinPath, detachPath, listPath, archivedDocumentMessage, nextInList } from '../documents/documents-pure.js';
import { recordPinDocument, recordStateDocument } from '../documents/documents-rail-store.js';
import { layerPath } from '../documents/documents-screen-pure.js';
import { doneForm } from './decks-pure.js';
import { tp } from '../i18n/i18n-pure.js';
import { documentFeedbackPath, pastLabel } from './decks-pure.js';
import { pendingRemarkCount, roundAfterGesture } from './decks-round-pure.js';
import { anchorToSend, choicesElsewhere, passageLeft, sendDeckAnswer } from './decks-answer-pure.js';
import { IDENTITY_HUMAN, ic, shortName } from './decks-screen-shared.js';
import { onVersion } from './decks-version-pure.js';

/** @typedef {import('./decks-screen-work.js').DeckState} DeckState */
/** @typedef {import('./decks-screen-work.js').DeckLocal} DeckLocal */
/** @typedef {import('./decks-screen-work.js').DeckDrafts} DeckDrafts */
/** @typedef {import('./decks-screen-work.js').DeckWords} DeckWords */
/** @typedef {import('./decks-screen-work.js').DeckDoc} DeckDoc */
/** @typedef {import('./decks-screen-work.js').Failure} Failure */
/** @typedef {import('./decks-screen-work.js').HumanLine} HumanLine */
/** @typedef {import('./decks-screen-work.js').ListedDocument} ListedDocument */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3DeckLifecycleResponse} DeckLifecycle */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3DeckResponse} DeckWrite */
/**
 * @template {keyof import('../../../tests/front/types/api.generated').Routes} R
 * @typedef {import('../../../tests/front/types/api.generated').Routes[R]} Reply
 */

/** @param {HTMLElement} box @param {string} question @param {string} hint @param {HTMLButtonElement} yes @param {() => void} onConfirm */
function showConfirmDialog(box, question, hint, yes, onConfirm) {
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

/**
 * The document as the rules of the round read it: the cast is needed because the server writes
 * `null` where their type leaves the list out; they read both alike.
 * @param {DeckDoc | null} d
 */
const roundDoc = (d) => /** @type {import('./decks-round-pure.js').RoundDoc | null} */ (/** @type {unknown} */ (d));

/**
 * @typedef {{
 *   tid: number, docId: number, state: DeckState, back: () => void, read: () => Promise<boolean>,
 *   words: () => DeckWords, lineState: HTMLElement, setBanner: () => void, signalDoc: () => void,
 *   draw: (force?: boolean) => void, drawMenu: () => void, local: DeckLocal, brs: DeckDrafts,
 *   sendRemark: (block: number | null, anchor: null, body: string) => Promise<unknown>,
 *   box: HTMLElement, canWrite: () => boolean,
 *   pinB: HTMLElement, docActions: HTMLElement,
 * }} ActionsContext
 */

/** The action bar, redrawn by the actions. @typedef {ActionsContext & { drawActions: () => void, actionError: (e: Failure) => void }} LinkedContext */

/**
 * The actions on the document itself: detach, archive or restore, pin, and how a refusal is said.
 * @param {ActionsContext & { drawActions: () => void }} ctx
 */
function createDocumentActions({ tid, docId, state, back, read, words, lineState, setBanner, signalDoc, draw, drawMenu, drawActions }) {
  async function detachAction(/** @type {number | null} */ targetTid = null) {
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
      actionError(/** @type {Failure} */ (e));
    }
  }

  function actionError(/** @type {Failure} */ e) {
    const light = archivedDocumentMessage(e, words());
    lineState.hidden = false;
    clear(lineState).appendChild(light
      ? h('div', { class: 'error-line', role: 'alert', text: light }) : errorBox(e));
  }

  /** Archive for everyone, or restore. */
  async function archiveAction(/** @type {'archive' | 'restore'} */ action) {
    try {
      // the lifecycle answer on archive, the deck on restore
      /** @type {DeckLifecycle | DeckWrite} */
      const update = await api('POST', onVersion(archivePath(tid, 'travail', docId, action), state.doc?.round));
      if (state.unmounted) return;
      // the cast puts back the blocks of the screen as those of the document: the same blocks,
      // completed by the pure rules
      if (update && update.id) state.doc = /** @type {DeckDoc} */ ({ ...state.doc, ...update, blocks: (update.blocks && update.blocks.length) ? update.blocks : /** @type {unknown} */ (state.blocks) });
      state.menu = false;
      state.sig = '';
      setBanner();
      signalDoc();
      drawActions();
      draw(true);
    } catch (e) {
      actionError(/** @type {Failure} */ (e));
    }
  }

  /**
   * pin or unpin this document/deck in 1 click (direct toggle according to the active
   * state).
   */
  async function togglePin() {
    if (state.busy || !state.doc || state.doc.archived_at) return;
    state.busy = true;
    const action = state.doc.pinned_at ? 'unpin' : 'pin';
    try {
      /** @type {DeckWrite} */
      const update = await api('POST', pinPath(tid, 'travail', docId, action));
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
      if (!state.unmounted) actionError(/** @type {Failure} */ (e));
    }
  }

  return { detachAction, actionError, archiveAction, togglePin };
}

/**
 * The human's own list and what they do with the document: filing, leaving after a review,
 * reclassifying, going to the next one.
 * @param {LinkedContext & { archiveAction: (action: 'archive') => void }} ctx
 */
function createListActions({
  tid, docId, state, back, read, lineState, setBanner, signalDoc, drawMenu, box, words, drawActions, actionError, archiveAction,
}) {
  // -- what the human does with it
  // -----------------------------------------------------------

  /**
   * The document changes state in the human's list: the page, the breadcrumb and the thread
   * card show it right away.
   */
  function setHuman(/** @type {HumanLine} */ change) {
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

  /**
   * An action on the human's list, for this document alone (POST /api/v3/ui/documents/…):
   * `file` (the author will learn "read": the page is open), `unfile` (Put back in my
   * list), `new`. Resolves to whether the server confirmed the change.
   */
  async function listAction(/** @type {'file' | 'unfile' | 'new'} */ action) {
    if (state.busy) return false;
    state.busy = true;
    try {
      /** @type {{ newer?: number[] } | undefined} */
      const done = await api('POST', onVersion(listPath(action), state.doc?.round), { ids: [docId] });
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
      if (!state.unmounted) actionError(/** @type {Failure} */ (e));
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

  /**
   * "It's for me" / "It's a note between agents": the author receives a one-line sign.
   */
  async function reclassify(/** @type {DeckDoc['audience']} */ audience) {
    if (state.busy) return;
    state.busy = true;
    try {
      await api('POST', audiencePath(tid, docId), { audience });
    } catch (e) {
      state.busy = false;
      if (!state.unmounted) actionError(/** @type {Failure} */ (e));
      return;
    }
    state.busy = false;
    if (state.unmounted) return;
    state.doc = { .../** @type {DeckDoc} */ (state.doc), audience }; // a document is shown: its menu gave the order
    state.menu = false;
    drawMenu();
    recordStateDocument(tid, docId, { audience });
    signalDoc();
    drawActions();
    updateNext();
  }

  /** "For me" (GET /api/v3/ui/documents?view=for_me), for "Next ›". */
  /** @returns {Promise<ListedDocument[] | null>} */
  function readForMe() {
    return api('GET', '/api/v3/ui/documents?view=for_me&limit=200').then((/** @type {Reply<'GET /api/v3/ui/documents'>} */ r) => (r && r.items) || [], () => null);
  }

  /**
   * The next one of "For me" after this document: the known list keeps order once the
   * document is filed (`suivantDeListe`).
   */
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

  /**
   * "Archive for everyone…" is confirmed on screen: it leaves everyone's lists, agents
   * included.
   */
  function confirmArchiver() {
    state.menu = false;
    drawMenu();
    showConfirmDialog(box, tp('te.arch_confirm_q', { ce: words().ce }), tp('te.arch_confirm_d'),
      /** @type {HTMLButtonElement} */ (h('button', { class: 'btn danger', type: 'button', text: tp('docs.archive_all') })),
      () => archiveAction('archive'));
  }

  return { setHuman, listAction, reclassify, updateNext, goNext, confirmArchiver };
}

/**
 * Answering the document: one "Send".
 * @param {LinkedContext} ctx
 */
function createExitActions({ tid, docId, state, back, draw, signalDoc, brs, sendRemark, actionError }) {
  /**
   * Sends the texts typed on the panels and the general remark (if any), then the feedback.
   * It never files the deck. Once answered, the deck closes; one attached read-only stays,
   * since its choices are still to be made elsewhere.
   */
  async function sendPanelRemark(/** @type {number} */ id, /** @type {string} */ text, /** @type {any} */ anchor = null) {
    try {
      await sendRemark(id, anchor, text);
      state.cardPassage = passageLeft(state.cardPassage, id);
    } catch (e) {
      const panel = state.blocks.find((b) => b.id === id);
      const why = formatApiError(/** @type {Failure} */ (e)).why;
      throw Object.assign(new Error(why), {
        body: { why: tp('te.answer_panel_refused', { panel: panel ? shortName(panel) : `#${id}`, why }) },
      });
    }
  }

  async function exitPast() {
    if (state.busy || state.sending.size) return;
    state.busy = true;
    try {
      await sendDeckAnswer({
        drafts: brs,
        documentId: docId,
        blocks: state.blocks,
        postPanelRemark: sendPanelRemark,
        anchorOf: (/** @type {number} */ id) => anchorToSend(state.cardPassage, id, state.typedAnchors.get(id)),
        postRemark: (text) => sendRemark(null, null, text),
        postFeedback: () => api('POST', onVersion(documentFeedbackPath(tid, docId), state.doc?.round), { action: 'send' }),
      });
    } catch (e) {
      state.busy = false;
      if (!state.unmounted) { draw(true); actionError(/** @type {Failure} */ (e)); }
      return;
    }
    state.busy = false;
    if (state.unmounted) return;
    if (state.doc && choicesElsewhere(state.doc)) {
      state.doc = /** @type {DeckDoc} */ (roundAfterGesture(/** @type {import('./decks-round-pure.js').RoundDoc} */ (roundDoc(state.doc))));
    } else if (state.doc) {
      // the cast is needed: the pure rule returns a copy of the document it is given, typed
      // by the only fields it changes
      state.doc = { .../** @type {DeckDoc} */ (roundAfterGesture(/** @type {import('./decks-round-pure.js').RoundDoc} */ (roundDoc(state.doc)))), state: 'reviewed', answered: true, reviewed_at: new Date().toISOString() };
      signalDoc();
    }
    state.silentChoices = 0;
    state.feedbackSent = true;
    if (choicesElsewhere(state.doc)) draw(true);
    else back();
  }

  return exitPast;
}

/**
 * @param {LinkedContext & {
 *   reclassify: (audience: DeckDoc['audience']) => void, listAction: (action: 'file') => void,
 *   goNext: () => void,
 * }} ctx
 */
function createActionBar({ state, local, pinB, docActions, drawMenu, canWrite, reclassify, listAction, goNext }) {
  /**
   * The action bar. On phones, the main action alone; the others go into the ⋯ menu. Redrawn
   * only if what it shows changes.
   */
  function drawActions() {
    const d = state.doc;
    const cat = pageCategory(d);
    const filed = !!(state.human && state.human.state === 'filed');
    const tel = state.mode === 'mobile';
    const f = d && cat === 'trancher' ? doneForm(d, state.blocks) : null;
    const s = state.next;
    const past = pastLabel(state.silentChoices, pendingRemarkCount(roundDoc(d)));
    const aFeedback = (state.silentChoices + pendingRemarkCount(roundDoc(d))) > 0
      || (state.blocks || []).some((b) => !b.archived && (b.status === 'to_redo' || ((b.remarks || []).some((r) => !r.resolved_at && r.by && /** @type {import('./decks-blocks-pure.js').RemarkAuthor} */ (r.by).agent_type === IDENTITY_HUMAN))));
    const sig = [d ? 1 : 0, d && d.archived_at ? 1 : 0, d && d.pinned_at ? 1 : 0, cat, filed ? 1 : 0, tel ? 1 : 0, f ? `${f.shape}${f.remaining}` : '',
      s ? `${s.thread_id}:${s.id}` : '', canWrite() ? 1 : 0, past, aFeedback ? 1 : 0].join('|');
    if (sig === local.actionsSig) return;
    local.actionsSig = sig;
    const out = /** @type {HTMLElement[]} */ ([]);
    const button = (
      /** @type {string} */ text, /** @type {string} */ cssClass, /** @type {string} */ help,
      /** @type {() => void} */ run, /** @type {string} */ icon = '',
    ) => {
      const b = h('button', { class: `btn${cssClass ? ` ${cssClass}` : ''}`, type: 'button', title: help },
        icon ? ic(icon) : null, h('span', { text: text }));
      b.addEventListener('click', run);
      return b;
    };
    // Clean header: no duplicate "Valider & Ranger" button, no "gardé au calme" pill,
    // and Pin lives in the ⋯ menu. Keep only "C'est pour moi" (agent notes), "Ranger"
    // when read-only, and "Suivant ›" when applicable.
    pinB.hidden = true;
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

/**
 * the actions of a document in the deck screen: detach, archive, pin, the human's own list and what they do with it (past version, reclassify, next in the list), and the action bar.
 * @param {ActionsContext} ctx
 */
export function createDeckActions({
  tid, docId, state, back, read, words, lineState, setBanner, signalDoc, draw, drawMenu, local, brs,
  sendRemark, box, canWrite, pinB, docActions,
}) {
  const ctx = {
    tid, docId, state, back, read, words, lineState, setBanner, signalDoc, draw, drawMenu, local, brs,
    sendRemark, box, canWrite, pinB, docActions,
  };
  // the bar is built last: the actions it runs redraw it through this
  const drawActions = () => bar.drawActions();
  const { detachAction, actionError, archiveAction, togglePin } = createDocumentActions({ ...ctx, drawActions });
  const { listAction, reclassify, updateNext, goNext, confirmArchiver } = createListActions({ ...ctx, drawActions, actionError, archiveAction });
  const exitPast = createExitActions({ ...ctx, drawActions, actionError });
  /** Filing without answering: never loses nor sends an answer by surprise. */
  async function fileUnanswered(/** @type {boolean} */ unsent) {
    if (!unsent) { if (await listAction('file')) back(); return; }
    showConfirmDialog(box, tp('te.file_unsent_q'), tp('te.file_unsent_d'),
      /** @type {HTMLButtonElement} */ (h('button', { class: 'btn primary sends-agent', type: 'button', text: tp(choicesElsewhere(state.doc) ? 'te.answer_remark' : 'te.answer_mine') })),
      () => { exitPast(); });
  }
  const bar = createActionBar({ ...ctx, drawActions, actionError, reclassify, listAction, goNext });
  return { detachAction, actionError, archiveAction, togglePin, listAction, fileUnanswered, exitPast, reclassify, updateNext, goNext, confirmArchiver, drawActions };
}
