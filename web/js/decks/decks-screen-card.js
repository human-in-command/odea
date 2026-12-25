
import { clear, h, when } from '../core/core.js';
import { authorName, renderInline, renderMermaid } from '../messages/messages.js';
import { blockChoices, asksDecision, statusClass, attachmentKey, remarkAuthor, headerBody, sendClears, followDraft, isSection, remarksLabel, choiceShortcut, blockSign, cardTitle, classifyDeckAttachment } from './decks-pure.js';
import { choicesElsewhere, recommendedKey } from './decks-answer-pure.js';
import { tn, tp } from '../i18n/i18n-pure.js';
import { quoteTooLong, tooLongLabel, blockCommentButtonState, verdictButtonTitle, isContent } from './decks-pure.js';
import { STATUS_ICON, IDENTITY_HUMAN, ic, readableChoices } from './decks-screen-shared.js';
import { pendingRemarkIds } from './decks-round-pure.js';
import { onlyOpenField, passageAfterOpening, partRank, partCommentName } from './decks-fields-pure.js';
/** @typedef {import('../attachments/attachments-types-pure.js').Attachment} Attachment */
// Casts adapt DeckFile (optional name/type/size) to shared attachment renderers.

/** @typedef {import('./decks-screen-shared.js').DeckBlock} DeckBlock */
/** @typedef {import('./decks-screen-shared.js').DeckDeps} DeckDeps */

/** @typedef {import('./decks-screen-shared.js').Forwarded} Forwarded */

/**
 * @typedef {Pick<DeckDeps, 'sectionBody' | 'renderedText' | 'state' | 'content' | 'renders' | 'isNatureReading' | 'pill' | 'previousVerdictAndDiff' | 'versionsButton' | 'blockActions' | 'openPassageDiscussion' | 'choose' | 'brs' | 'passageQuote' | 'openBlockModal' | 'draw' | 'canWrite' | 'pendingPassage' | 'sendRemark' | 'showRefusal' | 'readOnlyReasonFor' | 'center' | 'openSheet' | 'focusInput' | 'decide'>} DeckCardArgs
 * @typedef {DeckCardArgs & Pick<DeckDeps, 'blockBody' | 'card' | 'note' | 'decision'> & { remarkButton: (b: DeckBlock, name?: string | null) => HTMLElement, blockTag: (...args: Parameters<((a0: DeckBlock) => void)>) => ReturnType<typeof blockTagOf>,
 *   part: (b: DeckBlock, rank: import('./decks-fields-pure.js').PartRank) => ReturnType<typeof partOf>,
 *   underRemarks: (...args: Parameters<((a0: DeckBlock) => void)>) => ReturnType<typeof underRemarksOf>,
 *   inputUnderCard: (...args: Parameters<((a0: DeckBlock) => void)>) => ReturnType<typeof inputUnderCardOf> }} DeckCardCtx
 */

/**
 * @param {DeckCardCtx} ctx
 * @param {DeckBlock} b
 */
function blockBodyOf(ctx, b) {
  const { sectionBody, renderedText, state, content, renders, blockTag, card } = ctx;
  if (isSection(b)) return sectionBody(b);
  if (b.type === 'attachment') {
    // Reuse cached attachment frame across redraws and refresh only its status tag.
    const frame = /** @type {HTMLElement} */ (renders.take(attachmentKey(b), () => content(b, state.mode === 'bureau' ? 'l' : 'm')));
    const st = frame.querySelector(':scope > .trv-st');
    if (st) st.remove();
    const tag = blockTag(b);
    if (tag) frame.appendChild(tag);
    return frame;
  }
  const t = cardTitle(b);
  return h('div', { class: 'trv-text' },
    h('div', { class: 'trv-text-h' }, h('span', { class: 'trv-num', text: `#${b.id}` }),
      blockTag(b)),
    t ? h('h3', { class: 'trv-card-t', text: t }) : null,
    renderedText(b.id, t ? headerBody(b) : b.content, 'msg-body trv-md'));
}

/**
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
      ...(b.contents || []).map((c, i, all) => part(c, partRank(all, i))),
      h('div', { class: 'trv-meta' }, h('span', {}, `${authorName(b.author)} · ${when(b.modified_at || b.created_at)} · `, versionsButton(b),
        b.archived ? ` · ${tp('core.palier_archive')}` : ''), actions),
      note(b), undecided ? null : decision(b), inputUnderCard(b),
    ].filter(Boolean));
  }
  art.addEventListener('click', (/** @type {MouseEvent} */ ev) => {
    if (/** @type {Element} */ (ev.target).closest('button, a, textarea, input, summary, th, .attachment-frame')) return;
    // Do not select card on click when text is selected so redraw does not clear it (#127).
    const s = getSelection();
    if (s && !s.isCollapsed) return;
    if (/** @type {Element} */ (ev.target).closest('mark.trv-pas')) { openPassageDiscussion(Number(/** @type {HTMLElement} */ (/** @type {Element} */ (ev.target).closest('[data-bloc]')).dataset.bloc)); return; }
    choose(b.id, false);
  });
  // Only keyboard focus-visible updates current card; script focus after click must not.
  art.addEventListener('focusin', () => {
    if (state.mode !== 'bureau' || b.id === state.current) return;
    let keyboard = false;
    try { keyboard = art.matches(':focus-visible') || !!art.querySelector(':focus-visible'); } catch (e) { keyboard = false; }
    if (keyboard) choose(b.id, false);
  });
  return art;
}

/**
 * @param {DeckCardCtx} ctx
 * @param {DeckBlock} b
 * @param {import('./decks-fields-pure.js').PartRank} rank
 */
function partOf(ctx, b, rank) {
  const { previousVerdictAndDiff, blockActions, blockBody, underRemarks, inputUnderCard, remarkButton } = ctx;
  const name = partCommentName(b, rank);
  const caption = b.type === 'attachment' && b.caption ? h('div', { class: 'trv-leg' }, renderInline(b.caption)) : null;
  const actions = blockActions(b);
  const choices = blockChoices(b).length ? decisionOf(ctx, b, true, name) : null;
  const rq = choices ? null : remarkButton(b, name);
  const cornered = !caption && !choices && b.type === 'attachment' && !!b.attachment
    && classifyDeckAttachment(b.attachment) === 'image';
  const foot = [caption, cornered ? null : rq, cornered ? null : actions, choices].filter(Boolean);
  return h('div', { class: `trv-part${b.archived ? ' archive' : ''}`, dataset: { bloc: b.id } }, ...[
    previousVerdictAndDiff(b),
    cornered ? h('div', { class: 'trv-part-img' }, blockBody(b), h('span', { class: 'trv-gb' }, rq, actions)) : blockBody(b),
    foot.length ? h('div', { class: 'trv-part-f' }, foot) : null,
    underRemarks(b),
    inputUnderCard(b),
  ].filter(Boolean));
}

/**
 * @param {DeckCardCtx} ctx
 * @param {DeckBlock} b
 */
function underRemarksOf(ctx, b) {
  const { state, brs, passageQuote, openBlockModal, draw, openSheet, center } = ctx;
  const phone = state.mode === 'mobile';
  // On mobile, show inline remarks only on panel parts lacking their own comment button.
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
      unsent ? h('span', { class: 'trv-draft-tag', text: tp('te.goes_with_answers') }) : null),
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
      h('span', { class: 'trv-rs-h' }, h('b', { text: tp('te.draft_cap') }), h('span', { class: 'trv-draft-tag', text: tp('te.not_noted_yet') })),
      h('span', { class: 'trv-rs-c', text: brs.read(b.id).replace(/\s+/g, ' ').trim() }));
    d.addEventListener('click', (/** @type {MouseEvent} */ ev) => {
      ev.stopPropagation();
      if (phone) {
        state.target = b.id;
        state.composerSig = '';
        openSheet(true);
        return;
      }
      openFieldOf(state, brs, b.id);
      draw(true);
      const ta = /** @type {HTMLElement | null} */ (center.querySelector(`.trv-inline-ta[data-bloc="${b.id}"]`));
      if (ta) ta.focus({ preventScroll: true });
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
 * @param {DeckCardCtx} ctx
 * @param {DeckBlock} b
 */
function inputUnderCardOf(ctx, b) {
  const { state, brs, passageQuote, draw, canWrite, pendingPassage, sendRemark, showRefusal, center } = ctx;
  if (state.mode !== 'bureau' || b.archived || !canWrite()) return null;
  const passage = pendingPassage(b.id);
  if (!state.openInputs.has(b.id)) return null;
  const ta = h('textarea', { class: 'trv-inline-ta', rows: '2',
    placeholder: tp('te.inline_ph', { id: b.id }),
    'aria-label': tp('te.inline_aria', { id: b.id }),
    dataset: { bloc: String(b.id), f: `ta${b.id}` } });
  ta.value = brs.read(b.id);
  followDraft(ta, (text) => {
    brs.type(b.id, text);
    const p = pendingPassage(b.id);
    if (p && text) state.typedAnchors.set(b.id, p.anchor);
  });
  const err = h('div', { class: 'cmp-stat', role: 'alert' });
  const close = h('button', { class: 'btn small', type: 'button', text: tp('common.close') });
  const ok = h('button', { class: 'btn small primary', type: 'button', text: tp('te.note_btn') });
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
    if (ev.key === 'Escape' && !ta.value.trim()) {
      ev.preventDefault(); ev.stopPropagation(); close.click();
      const rq = /** @type {HTMLElement | null} */ (center.querySelector(`[data-f="r${b.id}"]`));
      if (rq) rq.focus();
    }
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
 * @param {DeckDeps['state']} state
 * @param {DeckDeps['brs']} brs
 * @param {number} id
 */
export function openFieldOf(state, brs, id) {
  const passage = state.cardPassage;
  state.openInputs = onlyOpenField(id);
  state.cardPassage = passage ? passageAfterOpening(passage, id, brs.read(passage.block)) : null;
}

/**
 * @param {DeckCardCtx} ctx
 * @param {DeckBlock} b
 * @param {string | null} [name]
 */
function remarkButtonOf(ctx, b, name = null) {
  const { state, choose, brs, openBlockModal, draw, pendingPassage, readOnlyReasonFor, center, openSheet, focusInput } = ctx;
  const n = (b.remarks || []).length;
  const roReason = readOnlyReasonFor(b);
  const rqState = blockCommentButtonState({ readOnlyReason: roReason || undefined, remarkCount: n });
  const rq = h('button', { class: 'trv-rq', type: 'button', disabled: rqState.disabled, title: rqState.title, dataset: { f: `r${b.id}` },
    'aria-label': (name || tp('te.write_block_aria', { id: b.id, rem: remarksLabel(n) })) + (brs.has(b.id) ? tp('te.a_draft_suffix') : '') },
  ic('bulle'), n ? String(n) : null, brs.has(b.id) ? h('i', { class: 'trv-rq-br', 'aria-hidden': 'true' }) : null);
  rq.addEventListener('click', () => {
    if (rqState.mode === 'disabled') return;
    if (rqState.mode === 'modal_readonly') {
      openBlockModal(b.id);
      return;
    }
    if (pendingPassage(b.id)) state.cardPassage = null;
    if (state.mode === 'bureau') {
      openFieldOf(state, brs, b.id);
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
 * @param {boolean} [comment]
 * @param {string | null} [name]
 */
function decisionOf(ctx, b, comment = true, name = null) {
  const { state, choose, readOnlyReasonFor, decide, remarkButton } = ctx;
  const roReason = readOnlyReasonFor(b);
  const ch = blockChoices(b);
  if (!ch.length && !comment) return null;
  const rq = comment ? remarkButton(b, name) : null;
  if (!ch.length) return h('div', { class: 'trv-dec lire' }, rq);
  if (b.archived) return h('div', { class: 'trv-dec' }, h('span', { class: 'faint trv-dec-note', text: tp('te.archived_no_decide') }), rq);
  if (choicesElsewhere(state.doc)) return h('div', { class: 'trv-dec lire' }, readableChoices(b), rq);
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

/** @param {DeckCardArgs} deps */
export function createDeckCard({
  sectionBody, renderedText, state, content, renders, isNatureReading, pill, previousVerdictAndDiff, versionsButton, blockActions, openPassageDiscussion, choose, brs, passageQuote, openBlockModal, draw, canWrite, pendingPassage, sendRemark, showRefusal, readOnlyReasonFor, center, openSheet, focusInput, decide,
}) {
  const ctx = /** @type {DeckCardCtx} */ ({ sectionBody, renderedText, state, content, renders, isNatureReading, pill, previousVerdictAndDiff, versionsButton, blockActions, openPassageDiscussion, choose, brs, passageQuote, openBlockModal, draw, canWrite, pendingPassage, sendRemark, showRefusal, readOnlyReasonFor, center, openSheet, focusInput, decide });
  /** @type {DeckDeps['blockBody']} */
  const blockBody = (b) => blockBodyOf(ctx, b);
  /** @type {DeckCardCtx['blockTag']} */
  const blockTag = (b) => blockTagOf(ctx, b);
  /** @type {Forwarded} */
  const card = (b, asTile) => cardOf(ctx, b, asTile);
  /** @type {DeckCardCtx['part']} */
  const part = (b, rank) => partOf(ctx, b, rank);
  /** @type {DeckCardCtx['underRemarks']} */
  const underRemarks = (b) => underRemarksOf(ctx, b);
  /** @type {DeckDeps['note']} */
  const note = (b) => noteOf(ctx, b);
  /** @type {DeckCardCtx['inputUnderCard']} */
  const inputUnderCard = (b) => inputUnderCardOf(ctx, b);
  /** @type {DeckCardCtx['remarkButton']} */
  const remarkButton = (b, name) => remarkButtonOf(ctx, b, name);
  /** @type {DeckDeps['decision']} */
  const decision = (b) => /** @type {HTMLElement} */ (decisionOf(ctx, b));
  Object.assign(ctx, { blockBody, blockTag, card, part, underRemarks, note, inputUnderCard, remarkButton, decision });








  return { blockBody, card, note, decision };
}
