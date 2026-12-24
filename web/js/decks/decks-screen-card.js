/*
 * Odea v2 — the user's interface, decks-screen-card.js:
 * a block as a card in the deck screen: its body by kind, the tag, the card with its remarks and the input under it, the notes, and the decision buttons.
 *
 * Native ES module, no build tool; entry point and loading rules: decks-screen.js.
 */

import { clear, h, when } from '../core/core.js';
import { authorName, renderInline, renderMermaid } from '../messages/messages.js';
import { imageFrame, fileCard, videoReader, audioReader, thumbnail } from '../attachments/attachments.js';
import { rendered } from '../attachments/attachments-pure.js';
import { blockChoices, asksDecision, statusClass, attachmentKey, remarkAuthor, headerBody, sendClears, followDraft, isSection, documentMedia, remarksLabel, choiceShortcut, mediaRank, blockSign, cardTitle, fileOf, classifyDeckAttachment } from './decks-pure.js';
import { recommendedKey } from './decks-answer-pure.js';
import { tn, tp } from '../i18n/i18n-pure.js';
import { quoteTooLong, tooLongLabel, blockCommentButtonState, verdictButtonTitle, isContent } from './decks-pure.js';
import { STATUS_ICON, IDENTITY_HUMAN, ic } from './decks-screen-shared.js';
import { pendingRemarkIds } from './decks-round-pure.js';
/** @typedef {import('../attachments/attachments-types-pure.js').Attachment} Attachment */
// A deck file is read as an attachment by the shared renderers: its id is a string until it is saved,
// and its name, type and size are optional (DeckFile, decks-attachments-pure.js). The casts below only
// state that; nothing changes at run time.

/** @typedef {import('./decks-screen-shared.js').DeckBlock} DeckBlock */
/** @typedef {import('./decks-screen-shared.js').DeckDeps} DeckDeps */

/** @typedef {import('./decks-screen-shared.js').Forwarded} Forwarded */

/**
 * What `createDeckCard` receives, and what its functions share.
 * @typedef {Pick<DeckDeps, 'sectionBody' | 'renderedText' | 'tid' | 'state' | 'videoWorkshop' | 'renders' | 'isNatureReading' | 'pill' | 'previousVerdictAndDiff' | 'versionsButton' | 'blockActions' | 'openPassageDiscussion' | 'choose' | 'brs' | 'passageQuote' | 'openBlockModal' | 'draw' | 'canWrite' | 'pendingPassage' | 'sendRemark' | 'showRefusal' | 'readOnlyReasonFor' | 'grid' | 'center' | 'openSheet' | 'focusInput' | 'decide'>} DeckCardArgs
 * @typedef {DeckCardArgs & Pick<DeckDeps, 'blockBody' | 'card' | 'note' | 'decision'> & { remarkButton: (b: DeckBlock) => HTMLElement, blockTag: (...args: Parameters<((a0: DeckBlock) => void)>) => ReturnType<typeof blockTagOf>,
 *   part: (...args: Parameters<((a0: DeckBlock) => void)>) => ReturnType<typeof partOf>,
 *   underRemarks: (...args: Parameters<((a0: DeckBlock) => void)>) => ReturnType<typeof underRemarksOf>,
 *   inputUnderCard: (...args: Parameters<((a0: DeckBlock) => void)>) => ReturnType<typeof inputUnderCardOf> }} DeckCardCtx
 */

/**
 * @param {DeckCardCtx} ctx
 * @param {DeckBlock} b
 */
function blockBodyOf(ctx, b) {
  const { sectionBody, renderedText, tid, state, videoWorkshop, renders, blockTag, card } = ctx;
  if (isSection(b)) return sectionBody(b);
  if (b.type === 'attachment') {
    // an attachment block carries its file; the empty object only guards a malformed one
    const p = /** @type {import('./decks-blocks-pure.js').DeckAttachment} */ (b.attachment || {});
    const kind = classifyDeckAttachment(p);
    const attachment = fileOf(p);
    const attUrl = p.id ? `/api/v3/threads/${tid}/attachments/${p.id}` : '';
    const sizeStr = p.size ? (p.size < 1024 ? `${p.size} B` : p.size < 1048576 ? `${(p.size / 1024).toFixed(1)} KB` : `${(p.size / 1048576).toFixed(1)} MB`) : '';
    const triggerDownload = (/** @type {Event} */ ev) => {
      ev.preventDefault();
      ev.stopPropagation();
      if (!attUrl) return;
      fetch(attUrl, { credentials: 'same-origin', headers: { 'X-Odea-Interface': '1' } })
        .then((r) => (r.ok ? r.blob() : Promise.reject(new Error(String(r.status)))))
        .then((blob) => {
          const u = URL.createObjectURL(blob);
          const a = h('a', { href: u, download: p.name || 'file' });
          document.body.appendChild(a);
          a.click();
          a.remove();
          setTimeout(() => URL.revokeObjectURL(u), 5000);
        })
        .catch(() => {});
    };
    const attHeader = (/** @type {string} */ badge) => h('div', { class: 'trv-att-head' },
      h('span', { class: 'trv-num', text: `#${b.id}` }),
      h('span', { class: 'trv-att-name', text: p.name || 'File' }),
      badge ? h('span', { class: 'trv-att-badge', text: badge }) : null,
      sizeStr ? h('span', { class: 'trv-att-size', text: sizeStr }) : null,
      attUrl ? h('button', { class: 'trv-att-dl', type: 'button', title: p.name || 'Download', onclick: triggerDownload, text: '↓' }) : null);
    const sheet = () => (p.deleted || !attUrl
      ? h('div', { class: 'trv-sheet-card faint', text: p.deleted ? tp('te.file_deleted') : (p.name || 'Fichier') })
      : h('div', { class: 'trv-att-card' }, attHeader('')));
    const buildAttachmentNode = () => {
      if (kind === 'image') {
        // One click opens one thing: the image full screen, over the images of this document
        // only (with the remarks and the choices of the block beside it, `videoWorkshop`).
        const wrap = h('div', { class: 'trv-img' },
          imageFrame(tid, /** @type {Attachment} */ (attachment), { size: state.mode === 'bureau' ? 'l' : 'm', viewer: () => {
            const images = documentMedia(state.blocks);
            return { liste: images, index: mediaRank(images, b.id), answerable: false, assemblage: videoWorkshop(b), player: (/** @type {import('../viewer/viewer-pure.js').ViewerImage} */ v) => videoReader(tid, /** @type {Attachment} */ (v)), miniature: (/** @type {number | string} */ id) => thumbnail(tid, id, 's') };
          } }),
          h('span', { class: 'trv-num', text: `#${b.id}` }));
        return wrap;
      }
      if (kind === 'markdown' || kind === 'text' || kind === 'html') {
        const bodyBox = h('div', { class: 'trv-att-body faint', text: '…' });
        const card = h('div', { class: `trv-att-card trv-att-${kind}` },
          attHeader(kind === 'html' ? 'HTML' : kind === 'markdown' ? 'Markdown' : 'Text'),
          bodyBox);
        if (attUrl) {
          fetch(attUrl, { credentials: 'same-origin', headers: { 'X-Odea-Interface': '1' } })
            .then((r) => (r.ok ? r.text() : Promise.reject(new Error(String(r.status)))))
            .then((txt) => {
              bodyBox.classList.remove('faint');
              if (kind === 'markdown') {
                clear(bodyBox).appendChild(renderedText(b.id, txt, 'msg-body trv-md'));
                renderMermaid();
              } else if (kind === 'html') {
                const iframe = h('iframe', {
                  class: 'trv-html-frame',
                  sandbox: 'allow-scripts',
                  referrerpolicy: 'no-referrer',
                  title: p.name || 'HTML preview',
                });
                iframe.srcdoc = txt;
                clear(bodyBox).appendChild(iframe);
              } else {
                const pre = h('pre', { class: 'trv-code-att' }, h('code', { text: txt.length > 60000 ? `${txt.slice(0, 60000)}\n…` : txt }));
                clear(bodyBox).appendChild(pre);
              }
            })
            .catch(() => { bodyBox.textContent = p.name || 'Unable to load attachment'; });
        }
        return card;
      }
      if (kind === 'video' && attUrl) {
        return h('div', { class: 'trv-att-card trv-att-video' },
          attHeader('Video'),
          videoReader(tid, /** @type {Attachment} */ (attachment)));
      }
      if (kind === 'audio' && attUrl) {
        return h('div', { class: 'trv-att-card trv-att-audio' },
          attHeader('Audio'),
          audioReader(tid, /** @type {Attachment} */ (attachment)));
      }
      if (!p.deleted && rendered(attachment)) {
        return h('div', { class: 'trv-file' }, fileCard(tid, /** @type {Attachment} */ (attachment), {
          sheet: () => h('div', { class: 'trv-img' }, sheet(), h('span', { class: 'trv-num', text: `#${b.id}` })),
          num: b.id, caption: b.caption || undefined,
        }));
      }
      return h('div', { class: 'trv-img' }, sheet(), h('span', { class: 'trv-num', text: `#${b.id}` }));
    };
    // the frame (and the error replacing it) stays; the status tag changes
    // `take` returns what the builder made: here, always an element
    const frame = /** @type {HTMLElement} */ (renders.take(attachmentKey(b), buildAttachmentNode));
    const st = frame.querySelector(':scope > .trv-st');
    if (st) st.remove();
    const tag = blockTag(b);
    if (tag) frame.appendChild(tag);
    return frame;
  }
  // a "## title" block followed by real content is titled
  const t = cardTitle(b);
  return h('div', { class: 'trv-text' },
    h('div', { class: 'trv-text-h' }, h('span', { class: 'trv-num', text: `#${b.id}` }),
      blockTag(b)),
    t ? h('h3', { class: 'trv-card-t', text: t }) : null,
    renderedText(b.id, t ? headerBody(b) : b.content, 'msg-body trv-md'));
}

/**
 * The already set status, or "Commented" in place of "to see".
 * @param {DeckCardCtx} ctx
 * @param {DeckBlock} b
 */
function blockTagOf(ctx, b) {
  const { isNatureReading, pill } = ctx;
  if (isNatureReading()) return null;
  const s = blockSign(b, blockChoices(b));
  if (!s) return null;
  return h('span', { class: `trv-st st-${s.key}` }, pill(s.key), s.label);
}

/**
 * @param {DeckCardCtx} ctx
 * @param {DeckBlock} b
 * @param {boolean} [asTile]
 */
function cardOf(ctx, b, asTile = false) {
  const { state, isNatureReading, previousVerdictAndDiff, versionsButton, blockActions, openPassageDiscussion, choose, blockBody, part, underRemarks, note, inputUnderCard, decision, remarkButton } = ctx;
  const tileMode = asTile && b.type === 'attachment' && !b.contents && !isNatureReading() && state.mode === 'bureau';
  const decided = b.status && b.status !== 'to_review';
  // without choices, the comment button sits on the signature line rather than alone on a
  // row below it; on phones the bar at the bottom of the screen holds it
  const undecided = !blockChoices(b).length;
  const footer = [blockActions(b), undecided && state.mode !== 'mobile' ? remarkButton(b) : null].filter(Boolean);
  const actions = footer.length > 1 ? h('span', { class: 'trv-header-g' }, footer) : footer[0] || null;
  const art = h('article', {
    class: `trv-card st-${statusClass(b.status || '')}${tileMode ? ' is-tile' : ''}${decided ? ' is-decided' : ''}${b.id === state.current && state.sectionHeader === null ? ' foc' : ''}${b.archived ? ' archive' : ''}`,
    dataset: { bloc: b.id, f: `c${b.id}` },
    tabindex: '-1',
    'aria-label': [tp('te.block_n', { id: b.id }), b.archived ? tp('core.palier_archive')
      : ((blockSign(b, blockChoices(b)) || { label: '' }).label || (asksDecision(b) ? tp('trv.st_to_see') : '')).toLowerCase()].filter(Boolean).join(', '),
  });
  if (tileMode) {
    const capText = (b.caption || (b.attachment && b.attachment.name) || `#${b.id}`).trim();
    const capRow = h('div', { class: 'trv-tile-cap' },
      h('span', { class: 'trv-tile-title', title: capText }, b.caption ? renderInline(b.caption) : capText),
      h('span', { class: 'trv-tile-ver', text: `v${b.version || 1}` }));
    art.append(...[
      previousVerdictAndDiff(b),
      blockBody(b),
      capRow,
      note(b),
      undecided ? null : decision(b),
      underRemarks(b),
      inputUnderCard(b),
      h('div', { class: 'trv-meta trv-tile-meta' },
        h('span', {}, `${authorName(b.author)} · ${when(b.modified_at || b.created_at)} · `, versionsButton(b),
          b.archived ? ` · ${tp('core.palier_archive')}` : ''),
        actions),
    ].filter(Boolean));
  } else {
    art.append(...[
      previousVerdictAndDiff(b),
      blockBody(b),
      b.type === 'attachment' && b.caption ? h('div', { class: 'trv-leg' }, renderInline(b.caption)) : null,
      underRemarks(b),
      ...(b.contents || []).map(part),
      h('div', { class: 'trv-meta' }, h('span', {}, `${authorName(b.author)} · ${when(b.modified_at || b.created_at)} · `, versionsButton(b),
        b.archived ? ` · ${tp('core.palier_archive')}` : ''), actions),
      note(b), undecided ? null : decision(b), inputUnderCard(b),
    ].filter(Boolean));
  }
  art.addEventListener('click', (/** @type {MouseEvent} */ ev) => {
    if (/** @type {Element} */ (ev.target).closest('button, a, textarea, input, summary, th, .attachment-frame')) return;
    // a text selection stays: rendering would lose it (#127)
    const s = getSelection();
    if (s && !s.isCollapsed) return;
    if (/** @type {Element} */ (ev.target).closest('mark.trv-pas')) { openPassageDiscussion(Number(/** @type {HTMLElement} */ (/** @type {Element} */ (ev.target).closest('[data-bloc]')).dataset.bloc)); return; }
    choose(b.id, false);
  });
  // on the keyboard, the card taking focus becomes the current one (shortcuts and remarks
  // follow it); a focus set by script after a mouse click moves nothing
  art.addEventListener('focusin', () => {
    if (state.mode !== 'bureau' || b.id === state.current) return;
    let keyboard = false;
    try { keyboard = art.matches(':focus-visible') || !!art.querySelector(':focus-visible'); } catch (e) { keyboard = false; }
    if (keyboard) choose(b.id, false);
  });
  return art;
}

/**
 * A further content of a panel, inside the card of the block that opens it, which holds
 * the one comment button of the panel. What was written on the content itself stays under
 * it, and its choices, if it carries any, stay with it. Under an image with neither caption
 * nor choices, the actions would sit alone on a row: they go on the image's corner.
 * @param {DeckCardCtx} ctx
 * @param {DeckBlock} b
 */
function partOf(ctx, b) {
  const { previousVerdictAndDiff, blockActions, blockBody, underRemarks, inputUnderCard } = ctx;
  const caption = b.type === 'attachment' && b.caption ? h('div', { class: 'trv-leg' }, renderInline(b.caption)) : null;
  const actions = blockActions(b);
  const choices = decisionOf(ctx, b, false);
  const cornered = !caption && !choices && actions && b.type === 'attachment' && !!b.attachment
    && classifyDeckAttachment(b.attachment) === 'image';
  const foot = [caption, cornered ? null : actions, choices].filter(Boolean);
  return h('div', { class: `trv-part${b.archived ? ' archive' : ''}`, dataset: { bloc: b.id } }, ...[
    previousVerdictAndDiff(b),
    cornered ? h('div', { class: 'trv-part-img' }, blockBody(b), actions) : blockBody(b),
    foot.length ? h('div', { class: 'trv-part-f' }, foot) : null,
    underRemarks(b),
    inputUnderCard(b),
  ].filter(Boolean));
}

/**
 * Under each block on desktop: fixed-height remark area showing at most the last 2 remarks
 * (clamped to 2 lines each), plus "+ N autres" opening the block modal. Unsent human remarks
 * and local drafts carry a gold left border.
 * @param {DeckCardCtx} ctx
 * @param {DeckBlock} b
 */
function underRemarksOf(ctx, b) {
  const { state, brs, passageQuote, openBlockModal, draw, openSheet } = ctx;
  const phone = state.mode === 'mobile';
  // on phones, only a further content of a panel needs this: it has no button to reach
  // what was written on it
  if (state.mode !== 'bureau' && !(phone && isContent(b))) return null;
  const rs = b.remarks || [];
  const pendingIds = pendingRemarkIds(state.doc);
  const hasDraft = brs.has(b.id) && (phone || !state.openInputs.has(b.id));
  if (!rs.length && !hasDraft) return null;
  const shown = rs.slice(-2);
  const hiddenCount = Math.max(0, rs.length - shown.length);
  const items = shown.map((r) => {
    const a = remarkAuthor(r);
    const human = !!a && a.agent_type === IDENTITY_HUMAN;
    const unsent = human && pendingIds.has(/** @type {number} */ (r.id));
    const x = h('button', {
      class: `trv-rs-r${human ? ' humain' : ''}${unsent ? ' draft-unsent' : ''}`,
      type: 'button',
      role: 'listitem',
      title: tp('te.open_discussion'),
      dataset: { f: `rs${r.id}` },
    },
    h('span', { class: 'trv-rs-h' },
      h('b', { text: authorName(a) }),
      h('span', { class: 'faint', text: when(r.created_at || r.at) }),
      unsent ? h('span', { class: 'trv-draft-tag', text: tp('te.draft_tag') }) : null),
    passageQuote(r.anchor, 80, 'trv-rs-q'),
    h('span', { class: 'trv-rs-c', text: String(r.body || '').replace(/\s+/g, ' ').trim() }));
    x.addEventListener('click', (/** @type {MouseEvent} */ ev) => {
      if (/** @type {Element} */ (ev.target).closest('a')) return;
      ev.stopPropagation();
      openBlockModal(b.id);
    });
    return x;
  });
  if (hasDraft) {
    const d = h('button', { class: 'trv-rs-r humain draft-unsent', type: 'button', role: 'listitem' },
      h('span', { class: 'trv-rs-h' }, h('b', { text: tp('te.draft_cap') }), h('span', { class: 'trv-draft-tag', text: tp('te.goes_with_feedback') })),
      h('span', { class: 'trv-rs-c', text: brs.read(b.id).replace(/\s+/g, ' ').trim() }));
    d.addEventListener('click', (/** @type {MouseEvent} */ ev) => {
      ev.stopPropagation();
      if (phone) {
        state.target = b.id;
        state.composerSig = '';
        openSheet(true);
        return;
      }
      state.openInputs.add(b.id);
      draw(true);
    });
    items.push(d);
  }
  if (hiddenCount > 0) {
    const more = h('button', { class: 'trv-rs-more', type: 'button', text: tn('te.more_remarks', hiddenCount) });
    more.addEventListener('click', (/** @type {MouseEvent} */ ev) => { ev.stopPropagation(); openBlockModal(b.id); });
    items.push(more);
  }
  return h('div', { class: 'trv-rs', role: 'list', 'aria-label': tp('te.rem_on_block_aria', { id: b.id }) }, items);
}

/**
 * @param {DeckCardCtx} ctx
 * @param {DeckBlock} b
 */
function noteOf(ctx, b) {
  const { state } = ctx;
  const n = state.notes.get(b.id);
  return n ? h('div', { class: 'trv-note', role: 'alert', text: n }) : null;
}

/**
 * in Board mode on desktop, direct input of a remark right under the targeted card
 * (without a side drawer detour, without waking the agent before "Send my feedback to the
 * thread", and automatic switch to "To redo" if the card was still "To see").
 * @param {DeckCardCtx} ctx
 * @param {DeckBlock} b
 */
function inputUnderCardOf(ctx, b) {
  const { state, brs, passageQuote, draw, canWrite, pendingPassage, sendRemark, showRefusal } = ctx;
  if (state.mode !== 'bureau' || b.archived || !canWrite()) return null;
  const passage = pendingPassage(b.id);
  const open = state.openInputs.has(b.id) || brs.has(b.id) || !!passage;
  if (!open) return null;
  const ta = h('textarea', { class: 'trv-inline-ta', rows: '2',
    placeholder: tp('te.inline_ph', { id: b.id }),
    'aria-label': tp('te.inline_aria', { id: b.id }),
    dataset: { bloc: String(b.id), f: `ta${b.id}` } });
  ta.value = brs.read(b.id);
  followDraft(ta, (text) => brs.keep(b.id, text));
  const err = h('div', { class: 'cmp-stat', role: 'alert' });
  const close = h('button', { class: 'btn small', type: 'button', text: tp('common.close') });
  const ok = h('button', { class: 'btn small primary', type: 'button', text: tp('te.note_on_n', { id: b.id }) });
  close.addEventListener('click', (/** @type {MouseEvent} */ ev) => {
    ev.stopPropagation();
    state.openInputs.delete(b.id);
    if (passage) state.cardPassage = null;
    draw(true);
  });
  ok.addEventListener('click', async (/** @type {MouseEvent} */ ev) => {
    ev.stopPropagation();
    const text = ta.value.trim();
    if (!text) { ta.focus(); return; }
    ok.disabled = true;
    clear(err);
    try {
      await sendRemark(b.id, passage ? passage.anchor : null, text, { auto_resume: asksDecision(b) });
      if (sendClears(text, brs.read(b.id))) brs.keep(b.id, '');
      state.openInputs.delete(b.id);
      if (passage && state.cardPassage === passage) state.cardPassage = null;
      draw(true);
    } catch (e) {
      ok.disabled = false;
      showRefusal(err, e);
    }
  });
  ta.addEventListener('keydown', (/** @type {KeyboardEvent} */ ev) => {
    if (ev.key === 'Enter' && (ev.ctrlKey || ev.metaKey)) { ev.preventDefault(); ok.click(); }
    if (ev.key === 'Escape' && !ta.value.trim()) { ev.preventDefault(); ev.stopPropagation(); close.click(); }
  });
  const tooLong = passage && quoteTooLong(passage.anchor)
    ? h('p', { class: 'trv-pc-too-many', role: 'alert', text: tooLongLabel() }) : null;
  return h('div', { class: 'trv-inline-box' }, passageQuote(passage && passage.anchor, 300), tooLong, ta,
    h('div', { class: 'trv-inline-act' },
      h('span', { class: 'faint', text: asksDecision(b) ? tp('te.inline_quiet_redo') : tp('te.inline_quiet_read') }),
      close, ok),
    err);
}

/**
 * @param {DeckCardCtx} ctx
 * @param {DeckBlock} b
 */
function remarkButtonOf(ctx, b) {
  const { state, choose, brs, openBlockModal, draw, pendingPassage, readOnlyReasonFor, grid, center, openSheet, focusInput } = ctx;
  const n = (b.remarks || []).length;
  const roReason = readOnlyReasonFor(b);
  const rqState = blockCommentButtonState({ readOnlyReason: roReason || undefined, remarkCount: n });
  const rq = h('button', { class: 'trv-rq', type: 'button', disabled: rqState.disabled, title: rqState.title, dataset: { f: `r${b.id}` },
    'aria-label': tp('te.write_block_aria', { id: b.id, rem: remarksLabel(n) }) + (brs.has(b.id) ? tp('te.a_draft_suffix') : '') },
  ic('bulle'), n ? String(n) : null, brs.has(b.id) ? h('i', { class: 'trv-rq-br', 'aria-hidden': 'true' }) : null);
  rq.addEventListener('click', () => {
    if (rqState.mode === 'disabled') return;
    if (rqState.mode === 'modal_readonly') {
      openBlockModal(b.id);
      return;
    }
    if (pendingPassage(b.id)) state.cardPassage = null;
    if (state.mode === 'bureau' && !grid()) {
      state.openInputs.add(b.id);
      choose(b.id, false);
      draw(true);
      const ta = /** @type {HTMLElement | null} */ (center.querySelector(`.trv-inline-ta[data-bloc="${b.id}"]`));
      if (ta) ta.focus({ preventScroll: true });
      return;
    }
    state.target = b.id;
    state.composerSig = '';
    choose(b.id, false);
    if (state.mode === 'mobile') openSheet(true); else focusInput();
  });
  return rq;
}

/**
 * @param {DeckCardCtx} ctx
 * @param {DeckBlock} b
 * @param {boolean} [comment] the comment button closes the row; a further content of a
 *   panel has none
 */
function decisionOf(ctx, b, comment = true) {
  const { state, choose, readOnlyReasonFor, decide, remarkButton } = ctx;
  const roReason = readOnlyReasonFor(b);
  const ch = blockChoices(b);
  if (!ch.length && !comment) return null;
  const rq = comment ? remarkButton(b) : null;
  // a panel without choices asks no decision: it can still be commented on
  if (!ch.length) return h('div', { class: 'trv-dec lire' }, rq);
  if (b.archived) return h('div', { class: 'trv-dec' }, h('span', { class: 'faint trv-dec-note', text: tp('te.archived_no_decide') }), rq);
  // the buttons are the choices of the panel; an agent's choice, neutral, carries its
  // shortcut in place of the icon
  const advised = recommendedKey(b);
  return h('div', { class: `trv-dec${ch.length > 3 ? ' many' : ''}`, style: `--n:${ch.length}` }, ch.map((c, i) => {
    const s = c.key;
    const k = choiceShortcut(c, i, ch);
    const on = b.status === s;
    const reco = s === advised;
    const x = h('button', { class: `st-${statusClass(s)}${reco ? ' reco' : ''}${on ? ' on' : ''}`, type: 'button', 'aria-pressed': String(on),
      disabled: !!roReason || state.sending.has(b.id),
      title: verdictButtonTitle({ choiceLabel: reco ? tp('te.choice_recommended', { label: c.label }) : c.label, shortcut: k, isActive: on, readOnlyReason: roReason || undefined }),
      dataset: { f: `s${b.id}-${s}` } },
    STATUS_ICON[s] ? ic(STATUS_ICON[s]) : h('kbd', { class: 'trv-dec-k', 'aria-hidden': 'true', text: k }), h('span', { text: c.label }),
    reco ? h('span', { class: 'trv-advice', text: tp('pt.recommended_badge') }) : null);
    x.addEventListener('click', (/** @type {MouseEvent} */ ev) => { choose(b.id, false); decide(b.id, s, false, ev.detail > 0); });
    return x;
  }), rq);
}

/**
 * a block as a card in the deck screen: its body by kind, the tag, the card with its remarks and the input under it, the notes, and the decision buttons.
 * @param {DeckCardArgs} deps
 */
export function createDeckCard({
  sectionBody, renderedText, tid, state, videoWorkshop, renders, isNatureReading, pill, previousVerdictAndDiff, versionsButton, blockActions, openPassageDiscussion, choose, brs, passageQuote, openBlockModal, draw, canWrite, pendingPassage, sendRemark, showRefusal, readOnlyReasonFor, grid, center, openSheet, focusInput, decide,
}) {
  // the methods join just below
  const ctx = /** @type {DeckCardCtx} */ ({ sectionBody, renderedText, tid, state, videoWorkshop, renders, isNatureReading, pill, previousVerdictAndDiff, versionsButton, blockActions, openPassageDiscussion, choose, brs, passageQuote, openBlockModal, draw, canWrite, pendingPassage, sendRemark, showRefusal, readOnlyReasonFor, grid, center, openSheet, focusInput, decide });
  /** @type {DeckDeps['blockBody']} */
  const blockBody = (b) => blockBodyOf(ctx, b);
  /** @type {DeckCardCtx['blockTag']} */
  const blockTag = (b) => blockTagOf(ctx, b);
  /** @type {Forwarded} */
  const card = (b, asTile) => cardOf(ctx, b, asTile);
  /** @type {DeckCardCtx['part']} */
  const part = (b) => partOf(ctx, b);
  /** @type {DeckCardCtx['underRemarks']} */
  const underRemarks = (b) => underRemarksOf(ctx, b);
  /** @type {DeckDeps['note']} */
  const note = (b) => noteOf(ctx, b);
  /** @type {DeckCardCtx['inputUnderCard']} */
  const inputUnderCard = (b) => inputUnderCardOf(ctx, b);
  /** @type {DeckCardCtx['remarkButton']} */
  const remarkButton = (b) => remarkButtonOf(ctx, b);
  /** @type {DeckDeps['decision']} */
  const decision = (b) => /** @type {HTMLElement} */ (decisionOf(ctx, b));
  Object.assign(ctx, { blockBody, blockTag, card, part, underRemarks, note, inputUnderCard, remarkButton, decision });








  return { blockBody, card, note, decision };
}
