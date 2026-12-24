/*
 * Odea v2 — decks-screen-dialogs.js: modal window shell, section/move filing dialogs,
 * agent-view dialog, block correction dialog, and proposal review dialog extracted from
 * decks-screen.js.
 */

import { api, clear, h, when } from '../core/core.js';
import { openDialog } from '../core/dialog.js';
import { authorName } from '../messages/messages.js';
import { archivedDocumentMessage } from '../documents/documents-pure.js';
import { tn, tp } from '../i18n/i18n-pure.js';
import {
  afterForSection, movePath, sectionsPath, sectionBlocks, sectionContent, moveBody,
  SECTION_DESCRIPTION_MAX, SECTION_TITLE_MAX, targetsList, isSection, isLiveSection,
  mergeConflict, CAPTION_MAX, filingRefusal, replaceBlock, headerTitle, staleNotice,
  diffSummary, isCaptionCorrection, correctPath, decidePath, proposalPath, correctionBody,
  decidableItem, staleState, proposalsLabel, diffLines, REASON_MAX, openOnesOf,
  proposalRefusal, textToCorrect, proposalTitle, agentView,
} from './decks-pure.js';
import { shortName, windowName, nameIt } from './decks-screen-shared.js';
import { screenBlock } from './decks-screen-work.js';

/** @typedef {import('./decks-screen-work.js').DeckState} DeckState */
/** @typedef {import('./decks-screen-work.js').ScreenBlock} ScreenBlock */
/** @typedef {import('./decks-screen-work.js').DeckWords} DeckWords */
/** @typedef {import('./decks-screen-work.js').Failure} Failure */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3BlockResponse} BlockWrite */
/** @typedef {import('../../../tests/front/types/api.generated.js').ContentBlockCorrectedResponse} BlockCorrected */
/** @typedef {import('../../../tests/front/types/api.generated.js').ContentProposalCreateResponse} ProposalCreated */
/** @typedef {import('../../../tests/front/types/api.generated.js').ContentProposalAcceptResponse} ProposalAccepted */
/** @typedef {import('../../../tests/front/types/api.generated.js').ContentProposalDecisionResponse} ProposalDecided */
/**
 * @template {keyof import('../../../tests/front/types/api.generated').Routes} R
 * @typedef {import('../../../tests/front/types/api.generated').Routes[R]} Reply
 */
/** @typedef {import('./decks-remarks-pure.js').DeckRemark} DeckRemark */
/** @typedef {Reply<'GET /api/v3/threads/{thread_id}/proposals/{proposal_id}'>} Proposal */

/**
 * Builds the content of a window: receives its form and how a refusal is said there.
 * @typedef {(box: HTMLElement, say: (message: string) => void) => (Node | null | undefined)[]} WindowBody
 */

/**
 * @typedef {{
 *   state: DeckState, tid: number, docId: number, win: HTMLElement, canWrite: () => boolean,
 *   canFile: () => boolean, canCorrect: (block: ScreenBlock) => boolean,
 *   block: (id: number) => ScreenBlock | null, words: () => DeckWords,
 *   draw: (force?: boolean) => void, read: () => Promise<boolean>, showBlock: (id: number) => void,
 *   doSignal: (message: string, tone?: string) => void,
 * }} DialogsContext
 */

/** The windows of the screen, shared by the dialogs. @typedef {DialogsContext & ReturnType<typeof createWindowShell>} ShellContext */

/** @param {HTMLElement} box @param {string} label @param {() => Promise<string | null>} act @param {(m: string) => void} say @param {() => void} onCancel */
function buildWindowFooter(box, label, act, say, onCancel) {
  const ok = h('button', { class: 'btn primary', type: 'submit', text: label });
  const no = h('button', { class: 'btn', type: 'button', text: tp('common.cancel') });
  no.addEventListener('click', onCancel);
  box.addEventListener('submit', async (ev) => {
    ev.preventDefault();
    if (ok.disabled) return;
    ok.disabled = true;
    say('');
    const refusal = await act();
    if (refusal) { ok.disabled = false; say(refusal); }
  });
  return h('div', { class: 'trv-fen-a' }, no, ok);
}

/** @param {HTMLElement} win @param {HTMLElement} panel @param {string} labelledBy @param {() => void} onClose */
function openDeckModalForm(win, panel, labelledBy, onClose) {
  clear(win).append(panel);
  return openDialog({
    panelEl: panel,
    backdropEl: win,
    role: 'dialog',
    modal: true,
    labelledBy,
    onClose,
  });
}

/**
 * The window of the screen: opening, closing and the footer of its forms.
 * @param {DialogsContext} ctx
 */
function createWindowShell({ state, docId, win }) {
  /** @type {ReturnType<typeof openDialog> | null} */
  let dialogCtrl = null;

  /**
   * Opens the window `title`; `body` builds its content and receives `say(message)` to
   * show a refusal there. `cssClass`: `large` for a text to read or rework.
   */
  function openWindow(/** @type {string} */ title, /** @type {WindowBody} */ body, cssClass = '') {
    if (dialogCtrl && dialogCtrl.isOpen()) dialogCtrl.close({ restoreFocus: false });
    state.windowOpen = true;
    const t = h('h2', { id: `trv-fen-t${docId}`, text: title });
    const err = h('p', { class: 'trv-fen-err', role: 'alert', hidden: true });
    const say = (/** @type {string | null | undefined} */ m) => { err.textContent = m || ''; err.hidden = !m; };
    const f = h('form', { class: `trv-fen-b${cssClass ? ` ${cssClass}` : ''}` }, t);
    f.append(...body(f, say));
    f.insertBefore(err, f.lastChild);
    dialogCtrl = openDeckModalForm(win, f, t.id, () => {
      state.windowOpen = false;
      dialogCtrl = null;
      clear(win);
    });
  }

  function closeWindow(restoreFocus = true) {
    if (dialogCtrl) {
      dialogCtrl.close({ restoreFocus });
      return;
    }
    state.windowOpen = false;
    win.hidden = true;
    clear(win);
  }

  /** The footer buttons of a window; sending goes through the form. */
  function windowFooter(
    /** @type {HTMLElement} */ box, /** @type {string} */ label,
    /** @type {() => Promise<string | null>} */ act, /** @type {(m: string) => void} */ say,
  ) {
    return buildWindowFooter(box, label, act, say, () => closeWindow());
  }

  return { openWindow, closeWindow, windowFooter };
}

/**
 * What the agent receives, and filing: adding a section, moving a block.
 * @param {ShellContext} ctx
 */
function createFilingDialogs({ state, tid, docId, canFile, block, words, read, showBlock, openWindow, closeWindow, windowFooter }) {
  /** The block one is at, to propose a nearby place. */
  const hereBlock = () => (state.sectionHeader !== null ? state.sectionHeader : state.current);

  /** What the agent receives: the remark as `odea travail lire` shows it to them. */
  function agentDialog(/** @type {{ block?: number | null, remarks: Parameters<typeof agentView>[0][] }} */ f) {
    const b0 = f.block != null ? block(f.block) : null;
    const who = b0 ? b0.author : state.doc && state.doc.owner;
    openWindow(tp('tm.agent_view'), (box) => {
      box.addEventListener('submit', (ev) => ev.preventDefault());
      const close = h('button', { class: 'btn', type: 'button', text: tp('common.close') });
      close.addEventListener('click', () => closeWindow());
      return [
        h('p', { class: 'faint trv-agent-p', text: tp('te.agent_view_desc', { auteur: f.block != null ? tp('te.block_author_cap') : tp('te.doc_author_cap', { du: words().du }), qui: who ? `, ${authorName(who)},` : '', le: words().le }) }),
        h('span', { class: 'trv-kicker', text: `odea assemblage lire ${tid} ${docId}` }),
        h('pre', { class: 'trv-fen-pre trv-agent', text: f.remarks.map((r) => agentView(r).join('\n')).join('\n\n') }),
        h('div', { class: 'trv-fen-a' }, close)];
    }, 'large');
  }

  /**
   * "Add a section…": a title, a description, a place (before the block one is at, by
   * default).
   */
  function sectionDialog() {
    if (!canFile()) return;
    const aliveList = state.blocks.filter((b) => !b.archived);
    const here = hereBlock();
    openWindow(tp('te.add_sec_title'), (box, say) => {
      const title = h('input', { type: 'text', maxlength: String(SECTION_TITLE_MAX), required: true, autocomplete: 'off',
        placeholder: tp('te.sec_title_ph') });
      const desc = h('textarea', { rows: '3', maxlength: String(SECTION_DESCRIPTION_MAX),
        placeholder: tp('te.sec_desc_ph') });
      const or = h('select', {}, [...aliveList.map((b) => h('option', { value: String(b.id), text: tp('te.before_block', { id: b.id, nom: shortName(b) }) })),
        h('option', { value: '', text: tp('te.at_end_of', { du: words().du }) })]);
      or.value = aliveList.some((b) => b.id === here) ? String(here) : '';
      const footer = windowFooter(box, tp('te.add_btn'), async () => {
        const c = sectionContent(title.value, desc.value);
        if ('error' in c) { title.focus(); return c.error; }
        const after = afterForSection(state.blocks, or.value ? Number(or.value) : null);
        try {
          /** @type {BlockWrite} */
          const r = await api('POST', sectionsPath(tid, docId), { content: c.content, after });
          closeWindow();
          await read();
          const id = r && r.id;
          if (id) showBlock(id);
          return null;
        } catch (e) {
          return filingRefusal(/** @type {Failure} */ (e)) || tp('te.sec_add_failed');
        }
      }, say);
      return [h('label', { class: 'trv-fen-l' }, h('span', { text: tp('te.lbl_title') }), title),
        h('label', { class: 'trv-fen-l' }, h('span', { text: tp('te.lbl_desc') }), desc),
        h('label', { class: 'trv-fen-l' }, h('span', { text: tp('te.lbl_place') }), or), footer];
    });
  }

  /**
   * "Move…": the place to file the block; a section leaves with its blocks, or its title
   * alone.
   */
  function moveDialog(/** @type {number} */ id) {
    const b = block(id);
    if (!b || !canFile() || b.archived) return;
    const section = isLiveSection(b);
    const count = section ? sectionBlocks(state.blocks, id).length : 0;
    openWindow(section ? tp('te.move_sec_title', { titre: headerTitle(b) }) : tp('te.move_block_title', { id, nom: shortName(b) }), (box, say) => {
      const or = h('select', {});
      const fill = (/** @type {boolean} */ withIt) => {
        clear(or);
        const positioned = targetsList(state.blocks, id, withIt, (x) => shortName(x));
        for (const p of positioned) {
          or.appendChild(h('option', { value: String(p.after), disabled: p.current,
            text: p.current ? tp('te.current_place', { lib: p.label }) : p.label }));
        }
        const free = positioned.find((p) => !p.current);
        if (free) or.value = String(free.after);
      };
      let withIt = section && count > 0;
      const withChoice = section && count > 0 ? h('fieldset', { class: 'trv-fen-r' }, h('legend', { text: tp('te.what_moves') }),
        ...(/** @type {[boolean, string][]} */ ([[true, tn('te.sec_with_blocks', count)], [false, tp('te.title_only')]])).map(([v, lib]) => {
          const r = h('input', { type: 'radio', name: `trv-avec${docId}`, value: String(v), checked: v === withIt });
          r.addEventListener('change', () => { if (r.checked) { withIt = v; fill(withIt); } });
          return h('label', {}, r, h('span', { text: lib }));
        })) : null;
      fill(withIt);
      const footer = windowFooter(box, tp('te.move_btn'), async () => {
        if (!or.value || or.selectedOptions[0].disabled) return tp('te.pick_other_place');
        const refusal = await file(id, Number(or.value), withIt);
        if (!refusal) closeWindow();
        return refusal;
      }, say);
      return [withChoice, h('label', { class: 'trv-fen-l' }, h('span', { text: tp('docs.dismiss') }), or), footer].filter(Boolean);
    });
  }

  /** Sends the move; returns the readable refusal, or null. */
  async function file(/** @type {number} */ id, /** @type {number} */ after, /** @type {boolean} */ withBlocks) {
    const b = block(id);
    if (!b || !canFile()) return null;
    try {
      await api('POST', movePath(tid, id), moveBody(b, after, withBlocks));
      await read();
      showBlock(id);
      return null;
    } catch (err) {
      const e = /** @type {Failure} */ (err);
      if (e && e.body && e.body.error === 'stale_version') read();
      return filingRefusal(e) || tp('te.move_failed');
    }
  }

  return { agentDialog, sectionDialog, moveDialog, file };
}

/**
 * The correction of a block by the human.
 * @param {ShellContext} ctx
 */
function createCorrectDialog({ state, tid, block, words, canCorrect, draw, read, doSignal, openWindow, closeWindow, windowFooter }) {
  /**
   * "Correct…": the text (the caption of an attachment) to rework, an optional reason; the
   * correction applies right away. A 409 keeps the typed text and shows the current text, to
   * start again.
   */
  function correctDialog(/** @type {number} */ id) {
    const b0 = block(id);
    if (!b0 || !canCorrect(b0)) return;
    let base = b0;
    const caption = isCaptionCorrection(b0);
    openWindow(tp('te.edit_dlg_title', { nom: windowName(b0) }), (box, say) => {
      const input = caption
        ? h('input', { type: 'text', maxlength: String(CAPTION_MAX), autocomplete: 'off', placeholder: tp('te.caption_ph') })
        : h('textarea', { rows: isSection(b0) ? '5' : '12', class: 'trv-fen-text' });
      input.value = textToCorrect(b0);
      const reason = h('input', { type: 'text', maxlength: String(REASON_MAX), autocomplete: 'off', placeholder: tp('te.reason_ph') });
      const author = nameIt(b0.owner || b0.author);
      const current = h('div', { class: 'trv-fen-current', hidden: true });
      const showCurrent = (/** @type {ScreenBlock} */ b) => {
        const takeBack = h('button', { class: 'btn small', type: 'button', text: tp('te.reset_current') });
        takeBack.addEventListener('click', () => { input.value = textToCorrect(b); input.focus(); });
        clear(current).append(h('div', { class: 'trv-fen-current-h' }, h('span', { text: tp('te.current_text_v', { v: b.version }) }), takeBack),
          h('pre', { class: 'trv-fen-pre', text: textToCorrect(b) || tp('te.empty_paren') }));
        current.hidden = false;
      };
      const footer = windowFooter(box, tp('te.apply_edit'), async () => {
        const c = correctionBody(base, input.value, reason.value);
        if ('erreur' in c && c.erreur) { input.focus(); return c.erreur; }
        try {
          /** @type {BlockCorrected | ProposalCreated} */
          const r = await api('POST', correctPath(tid, id), 'corps' in c ? c.corps : undefined);
          const after = r && 'block' in r ? screenBlock(r.block) : null;
          if (after) state.blocks = replaceBlock(state.blocks, mergeConflict(block(id), after));
          closeWindow();
          const v = after ? tp('te.block_now_v', { id, v: after.version }) : '';
          doSignal(tp('te.edit_applied', { v }) + (r && r.woken ? ` ${tp('te.notified', { qui: author || tp('te.block_author_cap') })}` : ''), 'ok');
          draw(true);
          read();
          return null;
        } catch (err) {
          const e = /** @type {Failure} */ (err);
          const p = staleState(e);
          if (p) {
            base = p.bloc;
            state.blocks = replaceBlock(state.blocks, mergeConflict(block(id), p.bloc));
            draw();
            showCurrent(p.bloc);
            return tp('te.edit_conflict', { qui: nameIt(p.bloc.modified_by) || tp('trv.someone_cap'), v: p.version });
          }
          if (archivedDocumentMessage(e)) read();
          return proposalRefusal(e, words());
        }
      }, say);
      return [h('p', { class: 'trv-fen-notice', text: tp('te.edit_notice', { qui: author || tp('te.block_author_low') }) }),
        h('label', { class: 'trv-fen-l' }, h('span', { text: caption ? tp('te.lbl_caption') : isSection(b0) ? tp('te.lbl_title_desc') : tp('te.lbl_text_md') }), input),
        current,
        h('label', { class: 'trv-fen-l' }, h('span', { text: tp('te.lbl_reason') }), reason), footer];
    }, 'large');
  }

  return correctDialog;
}

/**
 * The open proposals of a block, to accept or refuse.
 * @param {ShellContext} ctx
 */
function createProposalDialogs({ state, tid, canWrite, block, words, draw, read, doSignal, openWindow, closeWindow }) {
  /** A proposal read: who, why, the diff; Accept, Refuse (optional reason). */
  function propositionCard(/** @type {Proposal} */ p, /** @type {number} */ id) {
    const lines = diffLines(p.diff);
    const bd = diffSummary(lines);
    const signs = /** @type {Record<string, string>} */ ({ ajout: '+', retrait: '−', contexte: '', saut: '⋯' });
    const stale = h('p', { class: 'trv-fen-err', role: 'status', hidden: !staleNotice(p), text: staleNotice(p) || '' });
    const body = p.operation === 'archive'
      ? h('p', { class: 'trv-prop-arch', text: tp('te.prop_arch_explain') })
      : lines.length ? h('div', { class: 'trv-diff', role: 'group', 'aria-label': `${tn('te.lines_added', bd.ajouts)}, ${tn('te.lines_removed', bd.retraits)}` },
        h('div', { class: 'trv-diff-b' }, h('span', { class: 'add-act', text: `+${bd.ajouts}` }), h('span', { class: 're', text: `−${bd.retraits}` }),
          h('span', { class: 'faint', text: p.caption != null && p.content == null ? tp('te.on_caption') : tp('te.lines_low') })),
        lines.map((l) => h('div', { class: `trv-diff-l ${l.genre}` }, h('span', { class: 'trv-diff-s', 'aria-hidden': 'true', text: signs[l.genre] }),
          h('span', { class: 'trv-diff-t', text: l.genre === 'saut' ? '' : l.texte }))))
        : h('p', { class: 'faint', text: tp('te.no_diff') });
    const cause = h('input', { type: 'text', maxlength: String(REASON_MAX), autocomplete: 'off', hidden: true,
      placeholder: tp('te.refuse_reason_ph'), 'aria-label': tp('te.refuse_reason_aria') });
    const refuse = h('button', { class: 'btn', type: 'button', text: tp('te.refuse') });
    const accept = h('button', { class: 'btn primary', type: 'button', text: tp('te.accept') });
    const err = h('p', { class: 'trv-fen-err', role: 'alert', hidden: true });
    const freeze = () => {
      const open = decidableItem(p) && canWrite();
      accept.disabled = !open || !!p.stale;
      refuse.disabled = !open;
    };
    freeze();
    const author = nameIt(p.author) || tp('te.its_author');
    async function decide(/** @type {'accept' | 'reject'} */ action) {
      accept.disabled = true;
      refuse.disabled = true;
      err.hidden = true;
      const r = cause.value.trim();
      try {
        /** @type {ProposalAccepted | ProposalDecided} */
        const rep = await api('POST', decidePath(tid, p.id, action), action === 'reject' && r ? { reason: r } : {});
        const x = block(id);
        const accepted = rep && 'block' in rep ? rep.block : null;
        if (accepted) state.blocks = replaceBlock(state.blocks, mergeConflict(x, screenBlock(accepted)));
        else if (x) state.blocks = replaceBlock(state.blocks, { ...x, open_proposals: openOnesOf(x).filter((/** @type {number} */ n) => n !== p.id) });
        closeWindow();
        const what = action === 'accept'
          ? tp('te.prop_accepted_msg', { pid: p.id, v: accepted ? tp('te.block_now_v', { id, v: accepted.version }) : '' })
          : tp('te.prop_refused_msg', { pid: p.id });
        doSignal(what + (rep && rep.woken ? ` ${tp('te.notified', { qui: author[0].toUpperCase() + author.slice(1) })}` : ''), 'ok');
        draw(true);
        read();
      } catch (err2) {
        const e = /** @type {Failure} */ (err2);
        const x = staleState(e);
        if (x) {
          state.blocks = replaceBlock(state.blocks, mergeConflict(block(id), x.bloc));
          p = { ...p, stale: true, block_version: x.version };
          stale.textContent = staleNotice(p);
          stale.hidden = false;
          draw();
        } else {
          if (e && e.body && e.body.error === 'proposal_closed') { p = { ...p, state: /** @type {Proposal['state']} */ (e.body.state || 'close') }; read(); }
          err.textContent = proposalRefusal(e, words());
          err.hidden = false;
          if (archivedDocumentMessage(e)) read();
        }
        freeze();
      }
    }
    accept.addEventListener('click', () => decide('accept'));
    refuse.addEventListener('click', () => {
      if (cause.hidden) {
        cause.hidden = false;
        refuse.textContent = tp('te.refuse_prop');
        cause.focus();
        return;
      }
      decide('reject');
    });
    cause.addEventListener('keydown', (/** @type {KeyboardEvent} */ ev) => { if (ev.key === 'Enter') { ev.preventDefault(); decide('reject'); } });
    return h('section', { class: 'trv-prop-c', 'aria-label': `Proposition ${p.id}` },
      h('div', { class: 'trv-prop-h' }, h('b', { text: proposalTitle(p, nameIt) }), h('span', { class: 'faint', text: `#${p.id} · ${when(p.at)}` })),
      p.reason ? h('p', { class: 'trv-prop-reason', text: p.reason }) : null,
      stale, body, cause, err,
      h('div', { class: 'trv-fen-a' }, refuse, accept));
  }

  /** The open proposals of a block, read one by one. */
  function propositionDialog(/** @type {number} */ id) {
    const b0 = block(id);
    const ps = openOnesOf(b0);
    if (!b0 || !ps.length) return;
    openWindow(tp('te.props_dlg_title', { p: ps.length > 1 ? proposalsLabel(ps.length) : tp('te.one_proposal'), nom: windowName(b0) }), (box) => {
      box.addEventListener('submit', (ev) => ev.preventDefault());
      const list = h('div', { class: 'trv-props' }, h('p', { class: 'faint', text: tp('common.loading') }));
      const close = h('button', { class: 'btn', type: 'button', text: tp('common.close') });
      close.addEventListener('click', () => closeWindow());
      Promise.all(ps.map((/** @type {number} */ p) => api('GET', proposalPath(tid, p)).then(
        (/** @type {Reply<'GET /api/v3/threads/{thread_id}/proposals/{proposal_id}'>} */ read) => ({ id: p, proposal: read, error: null }),
        (/** @type {Failure} */ error) => ({ id: p, proposal: null, error }),
      ))).then((items) => {
        if (!state.windowOpen || !list.isConnected) return;
        clear(list).append(...items.map((x) => (x.proposal
          ? propositionCard(x.proposal, id) : h('p', { class: 'trv-fen-err', text: `Proposition #${x.id} : ${proposalRefusal(x.error, words())}` }))));
        const first = list.querySelector('button:not(:disabled)');
        if (first) first.focus({ preventScroll: true });
      });
      return [list, h('div', { class: 'trv-fen-a' }, close)];
    }, 'large');
  }

  return propositionDialog;
}

/** @param {DialogsContext} ctx */
export function createDeckDialogs(ctx) {
  const shell = createWindowShell(ctx);
  const linked = { ...ctx, ...shell };
  const { agentDialog, sectionDialog, moveDialog, file } = createFilingDialogs(linked);
  const correctDialog = createCorrectDialog(linked);
  const propositionDialog = createProposalDialogs(linked);
  const { openWindow, closeWindow } = shell;
  return {
    openWindow,
    closeWindow,
    sectionDialog,
    moveDialog,
    file,
    agentDialog,
    correctDialog,
    propositionDialog,
  };
}
