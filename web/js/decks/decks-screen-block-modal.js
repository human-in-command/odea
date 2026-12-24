/*
 * Odea v2 — the user's interface, decks-screen-block-modal.js:
 * the block opened over the deck screen on a phone or from a card: the view switch, the selection bar over a passage, and the block modal with its remarks, decision and sources.
 *
 * Native ES module, no build tool; entry point and loading rules: decks-screen.js.
 */

import { clear, h, when } from '../core/core.js';
import { openDialog } from '../core/dialog.js';
import { authorName, renderText, renderInline, renderMermaid } from '../messages/messages.js';
import { asksDecision, attachmentKey, remarkAuthor, sendClears, followDraft, panelContents } from './decks-pure.js';
import { tp } from '../i18n/i18n-pure.js';
import { IDENTITY_HUMAN, abbreviate, shortName } from './decks-screen-shared.js';
import { pendingRemarkIds } from './decks-round-pure.js';
/** @typedef {import('../attachments/attachments-types-pure.js').Attachment} Attachment */
// A deck file is read as an attachment by the shared renderers: its id is a string until it is saved,
// and its name, type and size are optional (DeckFile, decks-attachments-pure.js). The casts below only
// state that; nothing changes at run time.

/** @typedef {import('./decks-screen-shared.js').DeckDeps} DeckDeps */
/** @typedef {import('./decks-screen-shared.js').PassageSelection} PassageSelection */

/** @typedef {import('./decks-screen-shared.js').Forwarded} Forwarded */

/**
 * What `createDeckBlockModal` receives, and what its functions share.
 * @typedef {Pick<DeckDeps, 'state' | 'stack' | 'openSheet' | 'actionsM' | 'selBar' | 'selQ' | 'bModal' | 'block' | 'visible' | 'tid' | 'content' | 'renders' | 'fullScreen' | 'blockBody' | 'passageQuote' | 'canWrite' | 'brs' | 'sendRemark' | 'draw' | 'showRefusal' | 'readOnlyReasonFor' | 'readOnlyCauseFor' | 'reopenThread' | 'decision' | 'panelOf'>} DeckBlockModalArgs
 * @typedef {DeckBlockModalArgs & Pick<DeckDeps, 'showBar' | 'renderBlockModal' | 'openBlockModal'> & { blockModalCtrl: ReturnType<typeof openDialog> | null,
 *   openView: (...args: Parameters<((a0: string) => void)>) => ReturnType<typeof openViewOf>,
 *   closeBlockModal: (...args: Parameters<((restoreFocus?: boolean) => void)>) => ReturnType<typeof closeBlockModalOf> }} DeckBlockModalCtx
 */

/** @param {any[]} rs @param {Set<number>} pendingIds the remarks of the round, from the server @param {(a: any, n: number) => any} passageQuote */
function renderBlockModalRemarks(rs, pendingIds, passageQuote) {
  return h('div', { class: 'trv-bmodal-rs' },
    rs.length ? rs.map((r) => {
      const a = remarkAuthor(r);
      const human = !!a && a.agent_type === IDENTITY_HUMAN;
      const unsent = human && pendingIds.has(r.id);
      return h('div', { class: `trv-bmodal-r${human ? ' humain' : ''}${unsent ? ' draft-unsent' : ''}` },
        h('div', { class: 'trv-rs-h' },
          h('b', { text: authorName(a) }),
          h('span', { class: 'faint', text: when(r.created_at || r.at) }),
          unsent ? h('span', { class: 'trv-draft-tag', text: tp('te.goes_with_answers') }) : null),
        passageQuote(r.anchor, 300),
        h('div', { class: 'msg-body trv-rs-b' }, renderText(r.body || '')));
    }) : [h('p', { class: 'faint trv-bmodal-empty', text: tp('te.no_block_remarks') })]);
}

/**
 * @param {ReturnType<typeof openDialog> | null} ctrl
 * @param {HTMLElement} bModal
 * @param {HTMLElement} panel
 * @param {string} label
 * @param {HTMLElement} initialFocus
 * @param {(reason: string, ctx: { restoreFocus: boolean }) => void} onClosed
 */
function openOrUpdateBlockModal(ctrl, bModal, panel, label, initialFocus, onClosed) {
  clear(bModal).append(panel);
  if (ctrl && ctrl.isOpen()) {
    ctrl.setPanel(panel);
    return ctrl;
  }
  return openDialog({
    panelEl: panel,
    backdropEl: bModal,
    role: 'dialog',
    modal: true,
    label,
    initialFocus,
    onClose: onClosed,
  });
}

// -- phones: touching a passage or its marker opens the sheet; a selection, the "Comment"
// bar
/**
 * @param {DeckBlockModalCtx} ctx
 * @param {string} view
 */
function openViewOf(ctx, view) {
  const { state, stack, openSheet } = ctx;
  state.sheetView = view;
  for (const x of /** @type {NodeListOf<HTMLElement>} */ (stack.querySelectorAll('mark.trv-pas'))) x.classList.toggle('actif', x.dataset.p === view);
  openSheet(true);
}

/**
 * @param {DeckBlockModalCtx} ctx
 * @param {PassageSelection | null} sel
 */
function showBarOf(ctx, sel) {
  const { state, actionsM, selBar, selQ } = ctx;
  state.selection = sel;
  // the single view redraws the phone actions: the bar comes back with a selection
  if (sel && !actionsM.contains(selBar)) actionsM.prepend(selBar);
  if (sel) selQ.textContent = `« ${abbreviate(sel.anchor.quote, 90)} »`;
  selBar.hidden = !sel;
  const d = /** @type {HTMLElement | null} */ (actionsM.querySelector('.trv-m-disc'));
  if (d) d.hidden = !!sel;
}

/**
 * @param {DeckBlockModalCtx} ctx
 * @param {boolean} [restoreFocus]
 */
function closeBlockModalOf(ctx, restoreFocus = true) {
  const { state, bModal } = ctx;
  if (ctx.blockModalCtrl) {
    ctx.blockModalCtrl.close({ restoreFocus });
    return;
  }
  const wasOpen = state.modalBlock != null;
  state.modalBlock = null;
  bModal.hidden = true;
  clear(bModal);
  if (wasOpen) ctx.draw(true);
}

/**
 * @param {DeckBlockModalCtx} ctx
 */
function renderBlockModalOf(ctx) {
  const { state, bModal, block, visible, content, fullScreen, renders, blockBody, passageQuote, canWrite, brs, sendRemark, draw, showRefusal, readOnlyReasonFor, readOnlyCauseFor, reopenThread, decision, panelOf, closeBlockModal, openBlockModal, renderBlockModal } = ctx;
  const id = state.modalBlock;
  if (id === null) { closeBlockModal(); return; }
  const b = block(id);
  if (!b) { closeBlockModal(); return; }
  const cards = (visible().cards || []).flatMap(panelContents);
  const idx = cards.findIndex((x) => x.id === id);
  const prevId = idx > 0 ? cards[idx - 1].id : null;
  const nextId = idx >= 0 && idx < cards.length - 1 ? cards[idx + 1].id : null;

  const btnPrev = h('button', { class: 'btn small', type: 'button', disabled: prevId === null, title: tp('te.prev_block_tip'), text: '←' });
  if (prevId !== null) btnPrev.addEventListener('click', () => openBlockModal(prevId));
  const btnNext = h('button', { class: 'btn small', type: 'button', disabled: nextId === null, title: tp('te.next_block_tip'), text: '→' });
  if (nextId !== null) btnNext.addEventListener('click', () => openBlockModal(nextId));
  const btnClose = h('button', { class: 'btn small', type: 'button', title: tp('te.close_esc'), 'aria-label': tp('common.close'), text: '✕' });
  btnClose.addEventListener('click', () => closeBlockModal());

  const capTitle = (b.caption || (b.attachment && b.attachment.name) || shortName(b) || `#${b.id}`).trim();
  const btnFull = h('button', { class: 'btn small', type: 'button', title: tp('te.full_screen'), 'aria-label': tp('te.full_screen'), text: '⤢' });
  btnFull.addEventListener('click', () => fullScreen(b));

  const mHead = h('div', { class: 'trv-bmodal-head' },
    h('div', { class: 'trv-bmodal-title' },
      h('span', { class: 'trv-num', text: `#${b.id}` }),
      h('strong', { text: capTitle }),
      idx >= 0 ? h('span', { class: 'faint', text: `(${idx + 1} / ${cards.length})` }) : null),
    h('div', { class: 'trv-bmodal-nav' }, btnPrev, btnNext, b.archived ? null : btnFull, btnClose));

  // Large block preview: every content of the panel, drawn as on the page
  const mediaEl = h('div', { class: 'trv-bmodal-body' }, panelContents(b).map((c) => h('div', {},
    c.type === 'attachment' ? [renders.take(`m${attachmentKey(c)}`, () => content(c, 'l')), c.caption ? h('div', { class: 'trv-leg' }, renderInline(c.caption)) : null] : blockBody(c))));

  // Full discussion list
  const rs = b.remarks || [];
  const remList = renderBlockModalRemarks(rs, pendingRemarkIds(state.doc), passageQuote);

  // Inline reply composer inside modal, or explicit read-only notice.
  let replyBox = null;
  if (canWrite() && !b.archived) {
    const ta = h('textarea', { class: 'trv-inline-ta', rows: '2', placeholder: tp('te.inline_ph', { id: b.id }),
      dataset: { bloc: String(b.id), f: `mta${b.id}` } });
    ta.value = brs.read(b.id);
    followDraft(ta, (text) => brs.type(b.id, text));
    const err = h('div', { class: 'cmp-stat', role: 'alert' });
    const ok = h('button', { class: 'btn small primary', type: 'button', text: tp('te.note_on_n', { id: b.id }) });
    ok.addEventListener('click', async () => {
      const text = ta.value.trim();
      if (!text) { ta.focus(); return; }
      ok.disabled = true;
      clear(err);
      try {
        await sendRemark(b.id, null, text, { auto_resume: asksDecision(b) });
        if (sendClears(text, brs.read(b.id))) brs.keep(b.id, '');
        draw(true);
        renderBlockModal();
      } catch (e) {
        ok.disabled = false;
        showRefusal(err, e);
      }
    });
    ta.addEventListener('keydown', (/** @type {KeyboardEvent} */ ev) => {
      if (ev.key === 'Enter' && (ev.ctrlKey || ev.metaKey)) { ev.preventDefault(); ok.click(); }
    });
    replyBox = h('div', { class: 'trv-bmodal-reply' }, ta, h('div', { class: 'trv-inline-act' }, ok), err);
  } else {
    const roReason = readOnlyReasonFor(b);
    const roCause = readOnlyCauseFor(b);
    /** @type {HTMLButtonElement | null} */
    let reopenBtn = null;
    if (roCause === 'thread_closed') {
      /** @type {HTMLButtonElement} */
      const btn = h('button', { class: 'btn small primary', type: 'button', text: tp('te.reopen_to_comment') });
      btn.addEventListener('click', () => reopenThread(btn));
      reopenBtn = btn;
    }
    replyBox = h('div', { class: 'trv-bmodal-ro', role: 'status' },
      h('span', { class: 'faint', text: roReason }),
      reopenBtn);
  }

  const panel = h('div', { class: 'trv-bmodal' },
    mHead,
    h('div', { class: 'trv-bmodal-grid' },
      h('div', { class: 'trv-bmodal-left' },
        mediaEl,
        decision(block(panelOf(id)) || b)),
      h('div', { class: 'trv-bmodal-right' },
        h('div', { class: 'trv-bmodal-rtitle', text: `Discussion (${rs.length})` }),
        remList,
        replyBox)));
  ctx.blockModalCtrl = openOrUpdateBlockModal(ctx.blockModalCtrl, bModal, panel, capTitle, btnClose, () => {
    state.modalBlock = null;
    ctx.blockModalCtrl = null;
    clear(bModal);
    ctx.draw(true);
  });
  renderMermaid();
}

/**
 * @param {DeckBlockModalCtx} ctx
 * @param {number} id
 */
function openBlockModalOf(ctx, id) {
  const { state, renderBlockModal } = ctx;
  state.modalBlock = id;
  renderBlockModal();
}

/**
 * the block opened over the deck screen on a phone or from a card: the view switch, the selection bar over a passage, and the block modal with its remarks, decision and sources.
 * @param {DeckBlockModalArgs} deps
 */
export function createDeckBlockModal({
  state, stack, openSheet, actionsM, selBar, selQ, bModal, block, visible, tid, content, fullScreen, renders, blockBody, passageQuote, canWrite, brs, sendRemark, draw, showRefusal, readOnlyReasonFor, readOnlyCauseFor, reopenThread, decision, panelOf,
}) {
  // the methods join just below
  const ctx = /** @type {DeckBlockModalCtx} */ ({ state, stack, openSheet, actionsM, selBar, selQ, bModal, block, visible, tid, content, fullScreen, renders, blockBody, passageQuote, canWrite, brs, sendRemark, draw, showRefusal, readOnlyReasonFor, readOnlyCauseFor, reopenThread, decision, panelOf, blockModalCtrl: null });
  /** @type {Forwarded} */
  const openView = (view) => openViewOf(ctx, view);
  /** @type {DeckDeps['showBar']} */
  const showBar = (sel) => showBarOf(ctx, sel);
  /** @type {DeckBlockModalCtx['closeBlockModal']} */
  const closeBlockModal = (restoreFocus) => closeBlockModalOf(ctx, restoreFocus);
  /** @type {DeckDeps['renderBlockModal']} */
  const renderBlockModal = () => renderBlockModalOf(ctx);
  /** @type {DeckDeps['openBlockModal']} */
  const openBlockModal = (id) => openBlockModalOf(ctx, id);
  Object.assign(ctx, { openView, showBar, closeBlockModal, renderBlockModal, openBlockModal });





  return { openView, showBar, closeBlockModal, renderBlockModal, openBlockModal };
}
