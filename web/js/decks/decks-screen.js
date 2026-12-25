/*
 * Odea v2 — the user's interface, decks-screen.js: a review deck with blocks in the
 * full-screen Documents view. The human decides block by block, in one action: Kept, To
 * redo, Discarded (the set button, touched again, puts back "to see"), and leaves a remark
 * that wakes the block's author alone.
 *
 * Desktop: on the left the summary (decided / total, counters) and the contents by section;
 * in the center the blocks, two neighboring attachments side by side; on the right, from
 * 1200 px, the answer (below the content on narrower screens): question, choices, remark and
 * one "Send". Shortcuts R, F, E, space (later), J / K, C, told by
 * the "?" button. Phones: one card per screen; a swipe turns to the next or previous one,
 * the buttons at the thumb decide.
 *
 * A text block starting with a Markdown title is a section heading, without buttons (until
 * sections exist). Three panels or more in a row with the same choices are one table
 * (decks-screen-table.js). The status leaves with the version read: a 409 `version_perimee` rereads
 * the block and says why, without losing anything (the remark in progress stays in its
 * input). Pure rules: decks-pure.js. Colors: Halo theme variables (odea.css).
 *
 * A remark draft per block, kept until a successful send, whatever happens to the view
 * (status, filter leaving no block, other block, reread, refusal); the chosen block
 * (`garde`) is found again when the filter changes, and stays on the right, with its input,
 * when the filter hides it. Filters form a "Show" selector in the plural, distinct from
 * decision buttons; an empty filter says why and can be removed.
 *
 * Continuation (end-to-end test): drafts live for the life of the page, not of the mount;
 * Escape in an input leaves it without closing the document, and leaving with a draft
 * storage does not keep is confirmed on screen; a draft hidden by a filter is signaled ("Go
 * back to it"); the 409 keeps remarks and says so plainly; focus follows the decision (next
 * card) and stays in the input after sending; on phones, the gesture also starts from the
 * image (a tap enlarges it).
 *
 * A file is added directly to the document, without going through the thread: dragged onto
 * the block column (a drop zone shows on hover), pasted (Ctrl+V outside input) or chosen
 * through "Add a file…" ("…" menu, and the line at the bottom of blocks on desktop). Files
 * wait in a tray, each with its optional caption (the file name stands in: the interface
 * does not rework a block afterwards), then leave one by one; progress and each refusal are
 * said plainly, and each added block takes its place without reloading everything. Only on
 * an open thread.
 *
 * A "## title" block followed by real content is a titled card (decks-pure.isHeader); a
 * section heading is chosen with one click (on phones, the section title above the card) and
 * receives remarks, without status buttons: no document is left without a possible remark.
 *
 * Mounted in the thread layer (`sansRetour`, `barre`), the screen no longer places its
 * header. The title stays that of the breadcrumb; "Show", the filters and the "…" menu go
 * into `barre`.
 *
 * The right column is the document discussion (all remarks, chronological). The composer is
 * global; the "on block #N" chip attaches it to a block. A block commented by a human counts
 * as handled. The shortcut bar is no longer on screen: the keys remain, a "?" in the top bar
 * says them. An archived document is read, without input.
 *
 * On opening, a visit (POST, once). The response says what was new before; a line at the top
 * summarizes it. It does not designate blocks: none is marked "new". For every document; it
 * marks it "opened" without taking it out of the list; "I'm done" files it on the human's
 * side only.
 *
 * A click (block, status, bubble) no longer makes the scroll jump. Rendered images and
 * Markdown pass from one rendering to the next, and the focus following a mouse decision
 * does not scroll.
 *
 * A document to read is a list of its blocks, the contents titled "In this document", the
 * block being read lit on scrolling. On phones, contents as chips under the bar, discussion
 * behind a button. A document to decide does not change.
 *
 * Decision buttons are the choices set by the agent (the document's `choix`, "Yes / No / I
 * don't know"…), Kept / To redo / Discarded without them. An agent's choice is neutral, with
 * its shortcut (1 to 6); the remark is always there. Filters, counters and bar follow the
 * same choices. On phones, they are written out above "Later" and the remark.
 *
 * A `section` block (title, description) reads as an intertitle and groups its blocks in "In
 * this document", foldable groups. A v65 server (the document carries `choix`) lets the
 * human file: "Add a section…", "Move…" a block or a section with its blocks, or drag a
 * contents line onto another (desktop).
 *
 * A PDF or archive shows as a preview card, an image as a thumbnail; a document to read puts
 * its neighboring images as a mosaic and neighboring files in pairs.
 *
 * On a v65 server (the block carries `propositions_ouvertes`), the human "Corrects…" a
 * block: the correction applies right away, signed by them, the author warned; a block
 * carrying an agent's proposal signals it, and opens it: its diff, "Accept", "Refuse".
 * "version N" opens the block history, which says the version from a proposal. Without v65,
 * none of these actions.
 *
 * A document to read is commented block by block. On desktop, the right column holds the
 * discussion of the document and the composer; on phones, a bottom sheet. A passage selected
 * in a card shows "Comment" (C); the remark leaves with its anchor (the quoted rendered text,
 * a few words around). Remarks on one passage follow in one card; a changed passage is no
 * longer highlighted, its card says so. A resolved card (v67, all its remarks) folds to one
 * line, without highlight, and can be reopened; without the field server side, neither
 * "Resolve" nor line. A single-block document has its text titles as contents.
 *
 * The remarks of the round (those not yet carried into a feedback) are the server's list
 * (`pending_remark_ids`, `pending_remarks` in the deck detail): the drafts they show and the
 * count on "Send" come from it, and a gesture by a human of the deck closes the round.
 */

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
 *   tid: number, docId: number, fil?: { state?: string, participants?: unknown[] } | null,
 *   retour: () => void, sansRetour?: boolean, barre?: HTMLElement | null,
 *   surDocument?: ((doc: object) => void) | null, surFil?: ((thread: any) => void) | null,
 * }} MountOptions
 */

/**
 * Mounts the screen of document `docId` of thread `tid` into `hote`. `fil`: the thread read
 * by the view (state, participants); `retour()` goes back to the document list.
 * `sansRetour`: mounted in the thread layer, the screen places neither its back button nor
 * its title: the layer's breadcrumb carries them. `barre`, if given, receives "Show", the
 * filters and the "…" menu. `surDocument(d)`: at each read, and when a decision changes
 * `a_voir`. `retour()` leads back to the thread (the unkept drafts question stays asked by
 * `quitter`). Returns { touche(ev) → true if the key is taken, demonter() }.
 */
export function mountWork(/** @type {HTMLElement} */ hostName, /** @type {MountOptions} */ { tid, docId, fil: thread, retour: leaveScreen, sansRetour: withoutBack = false, barre: bar = null, surDocument: onDocument = null, surFil: onThread = null }) {
  // current: the shown block; lastChosen: the last chosen by the person (found again when the
  // filter changes, and stays on the right if hidden).
  const state = createWorkState();
  // the mutable locals shared by the functions below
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
  // a file of the deck, drawn by the one table of renderers (`mediaViewer` comes below)
  const { content } = createDeckContent({
    tid, renderedText, mediaViewer: (b) => mediaViewer(b),
  });
  const { drawLeft } = createDeckLeft({
    visible, hostName, left: dom.left, docId, words, state, brs, choose: (...a) => choose(...a), choice, pill, showBlock: (...a) => showBlock(...a), canFile, file, doSignal: (...a) => doSignal(...a),
  });
  // the remark sending and the text of a block body (for the passages of a card): decks-remark-send.js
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
