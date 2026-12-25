
import { createRemarkSend } from './decks-remark-send.js';
import { pageDrafts } from './decks-screen-shared.js';
import { watchedDrafts } from './decks-review-pure.js';
import { createWorkState, createWorkGuards, buildWorkDom, bindSelectionBar, startWorkSession } from './decks-screen-work.js';
import { createUploadTray } from './decks-screen-upload.js';
import { createDeckDialogs } from './decks-screen-dialogs.js';
import { createCardPassages } from './decks-screen-card-passages.js';
import { createDeckMobile } from './decks-screen-mobile.js';
import { createDeckTop } from './decks-screen-top.js';
import { createDeckKeys } from './decks-screen-keys.js';
import { createDeckDecide } from './decks-screen-decide.js';
import { createDeckRemarks } from './decks-screen-remarks.js';
import { createDeckContent } from './decks-screen-content.js';
import { createDeckCard, openFieldOf } from './decks-screen-card.js';
import { createDeckCardHead } from './decks-screen-card-head.js';
import { createDeckBlockModal } from './decks-screen-block-modal.js';
import { createDeckLeft } from './decks-screen-left.js';
import { createDeckDraw } from './decks-screen-draw.js';
import { createDeckActions } from './decks-screen-actions.js';
import { createDeckReview } from './decks-screen-review.js';
import { createDeckAnswer, answersLabelOf } from './decks-screen-answer.js';
import { createDeckRead } from './decks-screen-read.js';
import { createDeckNav } from './decks-screen-nav.js';
import { createDeckTable } from './decks-screen-table.js';

/** @typedef {import('./decks-screen-work.js').DeckLocal} DeckLocal */

/**
 * @typedef {{
 *   tid: number, docId: number, thread?: { state?: string, participants?: unknown[] } | null,
 *   retour: () => void, withoutBack?: boolean, barre?: HTMLElement | null,
 *   surDocument?: ((doc: object) => void) | null, onThread?: ((thread: any) => void) | null,
 * }} MountOptions
 */

export function mountWork(/** @type {HTMLElement} */ hostName, /** @type {MountOptions} */ { tid, docId, thread, retour: leaveScreen, withoutBack = false, barre: bar = null, surDocument: onDocument = null, onThread = null }) {
  const state = createWorkState();
  const local = /** @type {DeckLocal} */ ({ threadState: thread && thread.state ? thread.state : null, actionsSig: '', tracking: 0, upToTargeted: 0 });
  const { openThread, isPastRound, canWrite, readOnlyCauseFor, readOnlyReasonFor, canFile, canCorrect, decidable } = createWorkGuards(state, local);
  let refreshSend = () => {};
  let refreshAnswer = () => {};
  const brs = watchedDrafts(pageDrafts(), (id, changed, typed) => {
    state.typedAnchors.delete(id);
    refreshSend();
    if (typed) refreshAnswer(); else if (changed) draw();
  });

  const { backB, onTitle, title, segG, seg, bMenu, menu, menuCtrl, help, helpCtrl, SHORTCUTS, closeHelp, destroyTop, corner, docActions, colsBar, sizeBar, bDiff } = createDeckTop({
    quit: () => quit(), state, drawMenu: () => drawMenu(), draw: (...a) => draw(...a), hostName,
  });
  const dom = buildWorkDom(hostName, state, withoutBack, bar, { backB, onTitle, title, sizeBar, bDiff, docActions, corner }, {
    onTogglePin: () => togglePin(),
  });
  const { onBackGesture, syncBack, back, quit, closeLeave } = createDeckNav({
    state, openSheet: (...a) => openSheet(...a), leaveScreen, brs, docId, box: dom.box, withoutBack, backB,
  });
  const { visible, ids, aShow, drawBack, block, panelOf, isNatureReading, modeDoc, laidOut, boardCols, words, choice, updateHelp, setCurrent, signalDoc, read, readingNote, setBanner } = createDeckRead({
    state, backLine: dom.backLine, draw: (...a) => draw(...a), right: dom.right, sheet: dom.sheet, mSom: dom.mSom, help, SHORTCUTS, tid, docId, onDocument, visitLine: dom.visitLine, hostName, lineState: dom.lineState, drawRoundTabs: () => drawRoundTabs(), drawActions: () => drawActions(), drawAnswer: () => drawAnswer(), readOnlyReasonFor, docBanner: dom.docBanner, local, reopenThread: (...a) => reopenThread(...a), archiveAction: (...a) => archiveAction(...a), listAction: (...a) => listAction(...a), detachAction: (...a) => detachAction(...a), announceVisit: () => announceVisit(),
  });
  const { openWindow, closeWindow, sectionDialog, moveDialog, file, agentDialog, correctDialog, propositionDialog } = createDeckDialogs({
    state, tid, docId, win: dom.win, canWrite, canFile, canCorrect, block, words, draw: (...a) => draw(...a), read, showBlock: (id) => showBlock(id), doSignal: (...a) => doSignal(...a),
  });
  const { chooseFiles, addFiles, closeRepo, canEscapeUpload, placeTray, stopUpload } = createUploadTray({
    state, tid, docId, hostName, frameCenter: dom.frameCenter, center: dom.center, box: dom.box, tray: dom.tray, veil: dom.veil, entry: dom.entry, canWrite, draw: (...a) => draw(...a), choose: (...a) => choose(...a), read,
  });
  const { drawRoundTabs, reopenThread } = createDeckReview({
    state, roundTabsEl: dom.roundTabsEl, read, local, tid, thread, onThread, lineState: dom.lineState, setBanner, drawActions: () => drawActions(), draw: (...a) => draw(...a), actionError: (...a) => actionError(...a),
  });
  const { detachAction, actionError, archiveAction, togglePin, listAction, fileUnanswered, exitPast, reclassify, updateNext, goNext, confirmArchiver, drawActions } = createDeckActions({
    tid, docId, state, back, read, words, lineState: dom.lineState, setBanner, signalDoc, draw: (...a) => draw(...a), drawMenu: () => drawMenu(), local, brs, sendRemark: (...a) => sendRemark(...a), box: dom.box, canWrite, pinB: dom.pinB, docActions,
  });
  const { syncLiveDrafts, renders, renderedText, draw, banner, draftBanner, drawMenu, pill } = createDeckDraw({
    local, isPastRound, state, modeDoc, boardCols, laidOut, choice, brs, left: dom.left, center: dom.center, stack: dom.stack, actionsM: dom.actionsM, mSom: dom.mSom, bModal: dom.bModal, hostName, composition: dom.composition, docId, signalDoc, drawActions, drawAnswer: () => drawAnswer(), visible, drawBack, updateHelp, drawLeft: () => drawLeft(), drawCenter: (...a) => drawCenter(...a), drawMobile: (...a) => drawMobile(...a), paintCardPassages: (...a) => paintCardPassages(...a), drawRemarks: () => drawRemarks(), title, onTitle, words, thread, colsBar, sizeBar, bDiff, isNatureReading, seg, aShow, segG, choose: (...a) => choose(...a), openSheet: (...a) => openSheet(...a), focusInput: () => focusInput(), bMenu, menu, menuCtrl, read, canWrite, chooseFiles, detachAction, confirmArchiver, canFile, sectionDialog, openThread, togglePin, listAction, goNext, reclassify,
  });
  const { content } = createDeckContent({
    tid, renderedText, mediaViewer: (b) => mediaViewer(b),
  });
  const { drawLeft } = createDeckLeft({
    visible, hostName, left: dom.left, docId, words, state, brs, choose: (...a) => choose(...a), choice, pill, showBlock: (...a) => showBlock(...a), canFile, file, doSignal: (...a) => doSignal(...a),
  });
  const { modeleTexte: textModel, montrerRefus: showRefusal, envoyerRemarque: sendRemark } = createRemarkSend({ state, tid, docId, block, read, words });
  const { drawMobile, openSheet, destroySheet, blockChip, showBlock, blockLink, closeAnswers } = createDeckMobile({
    state, answerEl: dom.answerEl, center: dom.center, stack: dom.stack, sheet: dom.sheet, selBar: dom.selBar, mProg: dom.mProg, mSom: dom.mSom, mSec: dom.mSec, filterM: dom.filterM, actionsM: dom.actionsM, brs, answersLabel: () => answersLabelOf({ state, brs, docId }), block, panelOf, choice, words, canWrite, openView: (...a) => openView(...a), banner, draftBanner, readOnlyReasonFor, chooseHeader: (...a) => chooseHeader(...a), blockActions: (...a) => blockActions(...a), sectionAttachment: (...a) => sectionAttachment(...a), card: (...a) => card(...a), decide: (...a) => decide(...a), doLater: () => doLater(), readingNote, decidable, turnCard: (...a) => turnCard(...a), aShow, ids, visible, choose: (...a) => choose(...a), draw, drawRemarks: () => drawRemarks(), focusInput: () => focusInput(), syncBack,
  });
  const { commentPassage, commentCurrentCardSelection, openPassageDiscussion, passageQuote, pendingPassage, paintCardPassages, stopCardPassages } = createCardPassages({
    state, center: dom.center, stack: dom.stack, cardFlow: dom.cardFlow, selBar: dom.selBar, canWrite, block, readOnlyReasonFor, textModel, openSheet, choose: (...a) => choose(...a), draw, openBlockModal: (...a) => openBlockModal(...a), showBar: (...a) => showBar(...a),
  });
  const { openView, showBar, closeBlockModal, renderBlockModal, openBlockModal } = createDeckBlockModal({
    state, stack: dom.stack, openSheet, actionsM: dom.actionsM, selBar: dom.selBar, selQ: dom.selQ, bModal: dom.bModal, block, visible, tid, content, fullScreen: (b) => fullScreen(b), renders, blockBody: (...a) => blockBody(...a), passageQuote, canWrite, brs, sendRemark, draw, showRefusal, readOnlyReasonFor, readOnlyCauseFor, reopenThread, decision: (...a) => decision(...a), panelOf,
  });
  bindSelectionBar(dom, state, { showBar, commentPassage });
  const { drawCenter, header, chooseHeader, sectionAttachment, sectionBody, blockActions, propositionsMark, previousVerdictAndDiff, versionsButton, historyDialog, mediaViewer, fullScreen } = createDeckCardHead({
    boardCols, center: dom.center, state, words, isNatureReading, seg, banner, draftBanner, laidOut, card: (...a) => card(...a), renderBlockModal, readOnlyReasonFor, brs, openBlockModal, focusInput: () => focusInput(), renderedText, draw, openSheet, renders, tid, content, canFile, moveDialog, canCorrect, correctDialog, propositionDialog, block, openWindow, closeWindow, canWrite, panelOf, decide: (...a) => decide(...a), sendRemark, drawTable: (...a) => drawTable(...a),
  });
  const { drawTable } = createDeckTable({
    state, brs, choose: (...a) => choose(...a), decide: (...a) => decide(...a), decideMany: (...a) => decideMany(...a), openBlockModal, readOnlyReasonFor, propositionsMark,
  });
  const { blockBody, card, note, decision } = createDeckCard({
    sectionBody, renderedText, state, content, renders, isNatureReading, pill, previousVerdictAndDiff, versionsButton, blockActions, openPassageDiscussion, choose: (...a) => choose(...a), brs, passageQuote, openBlockModal, draw, canWrite, pendingPassage, sendRemark, showRefusal, readOnlyReasonFor, center: dom.center, openSheet, focusInput: () => focusInput(), decide: (...a) => decide(...a),
  });
  function openInlineField(/** @type {number} */ id) {
    openFieldOf(state, brs, id);
    draw(true);
    const ta = /** @type {HTMLElement | null} */ (dom.center.querySelector(`.trv-inline-ta[data-bloc="${id}"]`));
    if (!ta) { state.openInputs.delete(id); draw(true); return false; }
    ta.focus({ preventScroll: true });
    (ta.closest('.trv-inline-box') || ta).scrollIntoView({ block: 'nearest' });
    return true;
  }
  const { drawRemarks, focusInput } = createDeckRemarks({
    state, sheet: dom.sheet, openSheet, headRem: dom.headRem, listRem: dom.listRem, composition: dom.composition, right: dom.right, block, canWrite, words, blockLink, passageQuote, readingNote, blockChip, pendingPassage, brs, docId, draw, tid, read, sendRemark, showRefusal,
  });
  const { doSignal, choose, go, turnCard, doLater, decide, decideMany } = createDeckDecide({
    signal: dom.signal, setCurrent, panelOf, draw, state, center: dom.center, ids, stack: dom.stack, block, canWrite, syncLiveDrafts, tid, docId, words, read,
  });
  const { drawAnswer, drawSendNow } = createDeckAnswer({
    state, local, answerEl: dom.answerEl, closeAnswers, tid, docId, brs, isPastRound, canWrite, readOnlyReasonFor, openThread, reopenThread, read, archiveAction, listAction, isNatureReading, exitPast, showBlock: (id) => showBlock(id), fileUnanswered,
  });
  refreshSend = drawSendNow;
  refreshAnswer = drawAnswer;
  const { takeKey, setMode, resize, announceVisit } = createDeckKeys({
    state, visible, openBlockModal, draw, hostName, drawMenu, openSheet, canEscapeUpload, closeRepo, quit, choose, block, isNatureReading, decide, doLater, go, commentCurrentCardSelection, canWrite, drawRemarks, focusInput, openInlineField, bar, placeTray, showBar, tid, docId, signalDoc, drawActions, visitLine: dom.visitLine,
  });

  const session = startWorkSession(hostName, state, bar, {
    setMode, placeTray, resize, updateHelp, setBanner, read, updateNext, takeKey,
    onBackGesture, stopUpload, destroyTop, destroySheet,
    closeWindow, closeBlockModal, closeLeave, stopCardPassages,
  });
  return { ...session, refresh: () => read(), round: () => (state.doc ? state.doc.round : null) };
}
