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

/** the discussion of a document in the deck screen: the list of remarks, the reading of a list, the composition of a remark on a card or a passage, and the focus of its input. */
export function createDeckRemarks({
  state, sheet, openSheet, headRem, listRem, composition, right, block, canWrite, words, blockLink, passageQuote, readingNote, blockChip, pendingPassage, brs, docId, draw, tid, read, sendRemark, showRefusal,
}) {
  // -- document discussion (right on desktop, sheet on phones)
  function drawRemarks() {
    if (state.mode === 'mobile') {
      if (!sheet.firstChild) {
        const closeF = h('button', { class: 'docv-b', type: 'button', 'aria-label': tp('te.close_disc'), text: '✕' });
        closeF.addEventListener('click', () => openSheet(false));
        sheet.append(h('div', { class: 'trv-sheet-h' }, headRem, closeF), listRem, composition);
      }
    } else if (headRem.parentNode !== right || composition.parentNode !== right) {
      right.append(headRem, listRem, composition);
    }
    const sigL = `${(state.remarques || []).map((r) => r.id).join(',')}|${state.remErreur ? 1 : 0}`;
    if (sigL !== state.sigRem) {
      state.sigRem = sigL;
      drawList();
    }
    const target = state.cible != null ? block(state.cible) : null;
    const sigC = `${state.cible}|${canWrite() ? 1 : 0}|${state.doc && state.doc.archived_at ? 1 : 0}|${target && target.archived ? 1 : 0}`;
    if (sigC !== state.sigCompo) {
      state.sigCompo = sigC;
      drawComposition();
    }
  }

  function drawList() {
    const listScroll = listRem.scrollTop;
    const inBottom = !listRem.childElementCount || listScroll + listRem.clientHeight >= listRem.scrollHeight - 24;
    clear(headRem);
    clear(listRem);
    const rs = state.remarques || [];
    headRem.append(h('span', { class: 'trv-kicker', text: tp('te.discussion') }),
      h('span', { class: 'faint', text: remarksLabel(rs.length) }));
    if (state.remErreur && !rs.length) {
      listRem.appendChild(errorBox(state.remErreur));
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
    const grown = rs.length > state.nListe;
    state.nListe = rs.length;
    const mine = grown && rs[rs.length - 1].author && rs[rs.length - 1].author.agent_type === IDENTITY_HUMAN;
    listRem.scrollTop = inBottom || mine ? listRem.scrollHeight : listScroll;
  }

  function drawComposition() {
    clear(composition);
    const target = state.cible != null ? block(state.cible) : null;
    if (state.cible != null && !target) state.cible = null;
    const b = state.cible != null ? block(state.cible) : null;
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
    ta.value = onBlock ? brs.lire(b.id) : brs.lireDocument(docId);
    followDraft(ta, (text) => {
      if (onBlock) {
        const before = brs.a(b.id);
        brs.garder(b.id, text);
        if (before !== brs.a(b.id)) draw();
      } else brs.garderDocument(docId, text);
    });
    const warning = lengthWarning(ta);
    const error = h('div', { class: 'cmp-stat', role: 'alert' });
    const hint = h('span', { class: 'faint', text: tp('te.quiet_zero') });
    const ack = h('span', { class: 'doc-rem-ok trv-ack', role: 'status', hidden: true });
    let ackTimer = null;
    const showAck = (text) => {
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
        const r = await api('POST', remarkPath(tid, docId, onBlock ? b.id : null),
          remarkBody(text, passage ? passage.ancre : null, { silent: true, auto_resume: onBlock && asksDecision(b) }));
        if (passage && state.passageCarte === passage) state.passageCarte = null;
        if (onBlock) {
          if (sendClears(text, brs.lire(b.id))) {
            brs.garder(b.id, '');
            if (ta.isConnected) ta.value = '';
          }
          const x = block(b.id);
          const updated = mergeBlockRemark(x, r.block || null, r.remark);
          if (updated) state.blocs = replaceBlock(state.blocs, updated);
        } else if (sendClears(text, brs.lireDocument(docId))) {
          brs.garderDocument(docId, '');
          if (ta.isConnected) ta.value = '';
        }
        warning.refresh();
        const freshOne = r.remark ? remarkList(r.remark) : null;
        if (freshOne) state.remarques = [...(state.remarques || []), freshOne];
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
    ta.addEventListener('keydown', (ev) => {
      if (ev.key === 'Enter' && (ev.ctrlKey || ev.metaKey)) { ev.preventDefault(); send.click(); }
    });
    composition.append(...[onBlock ? blockChip(b) : null, passageQuote(passage && passage.ancre, 300),
      h('div', { class: 'trv-composition-c' }, ta, warning,
        h('div', { class: 'trv-composition-b' }, hint, ack, send)), error].filter(Boolean));
  }

  function focusInput() {
    const ta = composition.querySelector('textarea');
    if (ta) ta.focus({ preventScroll: false });
  }

  return { drawRemarks, focusInput };
}
