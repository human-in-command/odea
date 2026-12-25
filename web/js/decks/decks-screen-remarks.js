/*
 * Odea v2 — the user's interface, decks-screen-remarks.js:
 * the discussion of a document in the deck screen: the list of remarks, the reading of a list, the composition of a remark on a card or a passage, and the focus of its input.
 *
 * Native ES module, no build tool; entry point and loading rules: decks-screen.js.
 */

import { api, clear, errorBox, h, when } from '../core/core.js';
import { authorName, renderText } from '../messages/messages.js';
import { archivedDocumentMessage } from '../documents/documents-pure.js';
import { lengthWarning } from '../composer/composer.js';
import { ACK_MS, remarkPath, asksDecision, sendClears, followDraft, remarksLabel, remarkList, replaceBlock, mergeBlockRemark } from './decks-pure.js';
import { roundAfterRemark } from './decks-round-pure.js';
import { tp } from '../i18n/i18n-pure.js';
import { quoteTooLong, messagesLabel, tooLongLabel, squeeze, remarkBody } from './decks-pure.js';
import { IDENTITY_HUMAN, abbreviate } from './decks-screen-shared.js';
import { onVersion } from './decks-version-pure.js';

/** @typedef {import('./decks-screen-shared.js').DeckDeps} DeckDeps */

/** @typedef {import('../../../tests/front/types/api.generated.js').Routes} Routes */

/** @typedef {import('./decks-screen-shared.js').ScreenRemark} ScreenRemark */

/** @typedef {import('./decks-blocks-pure.js').BlockRemark} BlockRemark */

/** @typedef {import('./decks-screen-shared.js').DeckBlock} DeckBlock */

/**
 * What `createDeckRemarks` receives, and what its functions share.
 * @typedef {Pick<DeckDeps, 'state' | 'sheet' | 'openSheet' | 'headRem' | 'listRem' | 'composition' | 'right' | 'block' | 'canWrite' | 'words' | 'blockLink' | 'passageQuote' | 'readingNote' | 'blockChip' | 'pendingPassage' | 'brs' | 'docId' | 'draw' | 'tid' | 'read' | 'sendRemark' | 'showRefusal'>} DeckRemarksArgs
 * @typedef {DeckRemarksArgs & Pick<DeckDeps, 'drawRemarks' | 'focusInput'> & { drawList: (...args: Parameters<(() => void)>) => ReturnType<typeof drawListOf>,
 *   drawComposition: (...args: Parameters<(() => void)>) => ReturnType<typeof drawCompositionOf> }} DeckRemarksCtx
 */

// -- document discussion (right on desktop, sheet on phones)
/**
 * @param {DeckRemarksCtx} ctx
 */
function drawRemarksOf(ctx) {
  const { state, sheet, openSheet, headRem, listRem, composition, right, block, canWrite, drawList, drawComposition } = ctx;
  if (state.mode === 'mobile') {
    if (!sheet.firstChild) {
      const closeF = h('button', { class: 'docv-b', type: 'button', 'aria-label': tp('te.close_disc'), text: '✕' });
      closeF.addEventListener('click', () => openSheet(false));
      sheet.append(h('div', { class: 'trv-sheet-h' }, headRem, closeF), listRem, composition);
    }
  } else if (headRem.parentNode !== right || composition.parentNode !== right) {
    right.append(headRem, listRem, composition);
  }
  const sigL = `${(state.remarks || []).map((r) => r.id).join(',')}|${state.remarksError ? 1 : 0}`;
  if (sigL !== state.remarksSig) {
    state.remarksSig = sigL;
    drawList();
  }
  const target = state.target != null ? block(state.target) : null;
  const sigC = `${state.target}|${canWrite() ? 1 : 0}|${state.doc && state.doc.archived_at ? 1 : 0}|${target && target.archived ? 1 : 0}`;
  if (sigC !== state.composerSig) {
    state.composerSig = sigC;
    drawComposition();
  }
}

/**
 * @param {DeckRemarksCtx} ctx
 */
function drawListOf(ctx) {
  const { state, headRem, listRem, words, blockLink, passageQuote } = ctx;
  const listScroll = listRem.scrollTop;
  const inBottom = !listRem.childElementCount || listScroll + listRem.clientHeight >= listRem.scrollHeight - 24;
  clear(headRem);
  clear(listRem);
  const rs = state.remarks || [];
  headRem.append(h('span', { class: 'trv-kicker', text: tp('te.discussion') }),
    h('span', { class: 'faint', text: remarksLabel(rs.length) }));
  if (state.remarksError && !rs.length) {
    listRem.appendChild(errorBox(state.remarksError));
    return;
  }
  if (!rs.length) {
    listRem.appendChild(h('p', { class: 'faint trv-empty', text: tp('te.empty_disc', { ce: words().ce }) }));
    return;
  }
  for (const r of rs) {
    const human = r.author && r.author.agent_type === IDENTITY_HUMAN;
    listRem.appendChild(h('div', { class: `trv-r${human ? ' humain' : ''}` },
      h('div', { class: 'trv-r-h' }, h('b', { text: authorName(r.author) }),
        h('span', { class: 'faint', text: when(r.created_at) })),
      r.block != null ? blockLink(r.block) : null,
      passageQuote(r.anchor, 300),
      h('div', { class: 'msg-body trv-r-b' }, renderText(r.body))));
  }
  // the discussion only follows the bottom if one was there, at first render or for one's
  // own remark
  // one's own: only when it has just arrived (the list grew), not at each redraw
  const grown = rs.length > state.listCount;
  state.listCount = rs.length;
  const mine = grown && rs[rs.length - 1].author && rs[rs.length - 1].author.agent_type === IDENTITY_HUMAN;
  listRem.scrollTop = inBottom || mine ? listRem.scrollHeight : listScroll;
}

/**
 * @param {DeckRemarksCtx} ctx
 */
function drawCompositionOf(ctx) {
  const { state, composition, block, canWrite, words, passageQuote, readingNote, blockChip, pendingPassage, brs, docId, draw, tid, read } = ctx;
  clear(composition);
  const target = state.target != null ? block(state.target) : null;
  if (state.target != null && !target) state.target = null;
  const b = state.target != null ? block(state.target) : null;
  if (!canWrite()) {
    composition.appendChild(h('div', { class: 'faint trv-dec-note', text: readingNote() }));
    return;
  }
  if (b && b.archived) {
    composition.append(blockChip(b), h('div', { class: 'faint trv-dec-note', text: tp('te.block_arch_no_rem') }));
    return;
  }
  const onBlock = !!b;
  const passage = onBlock ? pendingPassage(b.id) : null;
  const ta = h('textarea', { class: 'cmp-text trv-composition-text', rows: '2',
    placeholder: onBlock ? tp('te.rem_block_ph', { id: b.id }) : tp('te.rem_doc_ph', { ce: words().ce }),
    'aria-label': onBlock ? tp('te.rem_block_aria', { id: b.id }) : tp('te.rem_doc_aria', { le: words().le }) });
  ta.value = onBlock ? brs.read(b.id) : brs.readDocument(docId);
  followDraft(ta, (text) => {
    if (onBlock) {
      const before = brs.has(b.id);
      brs.keep(b.id, text);
      const p = pendingPassage(b.id);
      if (p && text) state.typedAnchors.set(b.id, p.anchor);
      if (before !== brs.has(b.id)) draw();
    } else brs.keepDocument(docId, text);
  });
  const warning = lengthWarning(ta);
  const error = h('div', { class: 'cmp-stat', role: 'alert' });
  const hint = h('span', { class: 'faint', text: tp('te.quiet_zero') });
  const ack = h('span', { class: 'doc-rem-ok trv-ack', role: 'status', hidden: true });
  /** @type {ReturnType<typeof setTimeout> | undefined} */
  let ackTimer;
  const showAck = (/** @type {string} */ text) => {
    clearTimeout(ackTimer);
    ack.textContent = text;
    ack.hidden = !text;
    hint.hidden = !!text;
    if (text) ackTimer = setTimeout(() => showAck(''), ACK_MS);
  };
  const send = h('button', { class: 'btn primary', type: 'button', text: tp('te.note_btn') });
  send.addEventListener('click', async () => {
    const text = ta.value.trim();
    if (!text) { ta.focus(); return; }
    send.disabled = true;
    clear(error);
    showAck('');
    try {
      /** @type {Routes['POST /api/v3/ui/threads/{thread_id}/blocks/{block_id}/remarks'] | Routes['POST /api/v3/ui/threads/{thread_id}/decks/{document_id}/remarks']} */
      const r = await api('POST', onVersion(remarkPath(tid, docId, onBlock ? b.id : null), state.doc?.round),
        remarkBody(text, passage ? passage.anchor : null, { silent: true, auto_resume: onBlock && asksDecision(b) }));
      if (passage && state.cardPassage === passage) state.cardPassage = null;
      if (onBlock) {
        if (sendClears(text, brs.read(b.id))) {
          brs.keep(b.id, '');
          if (ta.isConnected) ta.value = '';
        }
        const x = block(b.id);
        const updated = mergeBlockRemark(x, // only a block answer carries `block`; a generated interface and the pure module's open
            // record type do not overlap for the checker: same JSON object
            /** @type {DeckBlock | null} */ (('block' in r && r.block) || null), /** @type {BlockRemark} */ (/** @type {unknown} */ (r.remark)));
        if (updated) state.blocks = replaceBlock(state.blocks, updated);
      } else if (sendClears(text, brs.readDocument(docId))) {
        brs.keepDocument(docId, '');
        if (ta.isConnected) ta.value = '';
      }
      warning.refresh();
      // a remark the server has just recorded carries its id
      const freshOne = r.remark ? /** @type {ScreenRemark | null} */ (remarkList(r.remark)) : null;
      if (freshOne) state.remarks = [...(state.remarks || []), freshOne];
      if (r.remark && state.doc) state.doc = roundAfterRemark(state.doc, r.remark.id);
      showAck(tp('te.noted_pass'));
      draw();
    } catch (e) {
      const light = archivedDocumentMessage(e, words());
      error.appendChild(light
        ? h('div', { class: 'error-line', role: 'alert', text: light }) : errorBox(e));
      if (light) read();
    } finally {
      send.disabled = false;
      if (ta.isConnected) ta.focus({ preventScroll: true });
    }
  });
  ta.addEventListener('keydown', (/** @type {KeyboardEvent} */ ev) => {
    if (ev.key === 'Enter' && (ev.ctrlKey || ev.metaKey)) { ev.preventDefault(); send.click(); }
  });
  composition.append(...[onBlock ? blockChip(b) : null, passageQuote(passage && passage.anchor, 300),
    h('div', { class: 'trv-composition-c' }, ta, warning,
      h('div', { class: 'trv-composition-b' }, hint, ack, send)), error].filter(Boolean));
}

/**
 * @param {DeckRemarksCtx} ctx
 */
function focusInputOf(ctx) {
  const { composition } = ctx;
  const ta = composition.querySelector('textarea');
  if (ta) ta.focus({ preventScroll: false });
}

/**
 * the discussion of a document in the deck screen: the list of remarks, the reading of a list, the composition of a remark on a card or a passage, and the focus of its input.
 * @param {DeckRemarksArgs} deps
 */
export function createDeckRemarks({
  state, sheet, openSheet, headRem, listRem, composition, right, block, canWrite, words, blockLink, passageQuote, readingNote, blockChip, pendingPassage, brs, docId, draw, tid, read, sendRemark, showRefusal,
}) {
  // the methods join just below
  const ctx = /** @type {DeckRemarksCtx} */ ({ state, sheet, openSheet, headRem, listRem, composition, right, block, canWrite, words, blockLink, passageQuote, readingNote, blockChip, pendingPassage, brs, docId, draw, tid, read, sendRemark, showRefusal });
  /** @type {DeckDeps['drawRemarks']} */
  const drawRemarks = () => drawRemarksOf(ctx);
  /** @type {DeckRemarksCtx['drawList']} */
  const drawList = () => drawListOf(ctx);
  /** @type {DeckRemarksCtx['drawComposition']} */
  const drawComposition = () => drawCompositionOf(ctx);
  /** @type {DeckDeps['focusInput']} */
  const focusInput = () => focusInputOf(ctx);
  Object.assign(ctx, { drawRemarks, drawList, drawComposition, focusInput });




  return { drawRemarks, focusInput };
}
