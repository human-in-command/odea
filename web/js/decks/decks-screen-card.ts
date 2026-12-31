
import { clear, h, when } from '../core/core.ts';
import { authorName, renderInline, renderMermaid } from '../messages/messages.ts';
import { blockChoices, asksDecision, statusClass, attachmentKey, remarkAuthor, headerBody, followDraft, isSection, remarksLabel, choiceShortcut, blockSign, cardTitle, classifyDeckAttachment } from './decks-pure.ts';
import { noteRemark } from './decks-gestures-run-pure.ts';
import { choicesElsewhere, recommendedKey } from './decks-answer-pure.ts';
import { tn, tp, currentAppLanguage } from '../i18n/i18n-pure.ts';
import { isInPreparation, panelChangedLabel, panelProgressState, panelProgressView } from './decks-progress-pure.ts';
import { captionCorrected, titleCorrected, quoteTooLong, tooLongLabel, blockCommentButtonState, verdictButtonTitle, isContent } from './decks-pure.ts';
import { STATUS_ICON, IDENTITY_HUMAN, ic, readableChoices } from './decks-screen-shared.ts';
import { pendingRemarkIds } from './decks-round-pure.ts';
import { onlyOpenField, passageAfterOpening, partRank, partCommentName } from './decks-fields-pure.ts';
export type Attachment = import('../attachments/attachments-types-pure.ts').Attachment;
// Casts adapt DeckFile (optional name/type/size) to shared attachment renderers.

export type DeckBlock = import('./decks-screen-shared.ts').DeckBlock;
export type DeckDeps = import('./decks-screen-shared.ts').DeckDeps;

export type Forwarded = import('./decks-screen-shared.ts').Forwarded;

export type DeckCardArgs = Pick<DeckDeps, 'sectionBody' | 'renderedText' | 'state' | 'content' | 'renders' | 'isNatureReading' | 'pill' | 'previousVerdictAndDiff' | 'blockActions' | 'openPassageDiscussion' | 'choose' | 'brs' | 'passageQuote' | 'openBlockModal' | 'draw' | 'canWrite' | 'pendingPassage' | 'sendRemark' | 'showRefusal' | 'readOnlyReasonFor' | 'center' | 'openSheet' | 'focusInput' | 'decide' | 'docId'>;
export type DeckCardCtx = DeckCardArgs & Pick<DeckDeps, 'blockBody' | 'card' | 'note' | 'decision'> & { remarkButton: (b: DeckBlock, name?: string | null) => HTMLElement, blockTag: (...args: Parameters<((a0: DeckBlock) => void)>) => ReturnType<typeof blockTagOf>,
   part: (b: DeckBlock, rank: import('./decks-fields-pure.ts').PartRank) => ReturnType<typeof partOf>,
   underRemarks: (...args: Parameters<((a0: DeckBlock) => void)>) => ReturnType<typeof underRemarksOf>,
   inputUnderCard: (...args: Parameters<((a0: DeckBlock) => void)>) => ReturnType<typeof inputUnderCardOf> };

function progressTag(b: DeckBlock) {
  const pv = panelProgressView(b);
  return h('span', { class: `trv-prog-pill is-${pv.state}` },
    pv.state === 'writing' ? h('span', { class: 'trv-prog-dot', 'aria-hidden': 'true' }) : null,
    pv.label);
}

function changedTag(b: DeckBlock) {
  const label = panelChangedLabel(b, currentAppLanguage());
  return label ? h('span', { class: 'trv-changed-tag', text: label }) : null;
}

function blockBodyOf(ctx: DeckCardCtx, b: DeckBlock) {
  const { sectionBody, renderedText, state, content, renders, blockTag } = ctx;
  if (isSection(b)) return sectionBody(b);
  const inPrep = isInPreparation(state.doc);
  if (b.type === 'attachment') {
    // Reuse cached attachment frame across redraws and refresh only its status tag.
    const frame = (renders.take(attachmentKey(b), () => content(b, state.mode === 'bureau' ? 'l' : 'm')) as HTMLElement);
    for (const old of frame.querySelectorAll(':scope > .trv-st, :scope > .trv-prog-pill, :scope > .trv-changed-tag')) old.remove();
    const tag = inPrep ? progressTag(b) : (changedTag(b) || blockTag(b));
    if (tag) frame.appendChild(tag);
    return frame;
  }
  const t = cardTitle(b);
  const bodyText = t ? headerBody(b) : b.content;
  const isEmptyPlanned = inPrep && panelProgressState(b) === 'to_write' && !(bodyText && bodyText.trim());
  return h('div', { class: 'trv-text' },
    h('div', { class: 'trv-text-h' }, h('span', { class: 'trv-num', text: `#${b.id}` }),
      inPrep ? progressTag(b) : changedTag(b),
      inPrep ? null : blockTag(b)),
    t ? h('h3', { class: `trv-card-t${titleCorrected(b) ? ' trv-corr-all' : ''}`, text: t }) : null,
    isEmptyPlanned
      ? h('p', { class: 'trv-to-write-empty', text: tp('te.panel_to_write_body') })
      : renderedText(b.id, bodyText, 'msg-body trv-md'));
}

function blockTagOf(ctx: DeckCardCtx, b: DeckBlock) {
  const { isNatureReading, pill } = ctx;
  if (isNatureReading()) return null;
  const s = blockSign(b, blockChoices(b));
  if (!s) return null;
  return h('span', { class: `trv-st st-${s.key}` }, pill(s.key), s.label);
}

function cardOf(ctx: DeckCardCtx, b: DeckBlock, asTile: boolean = false) {
  const { state, isNatureReading, previousVerdictAndDiff, blockActions, openPassageDiscussion, choose, blockBody, part, underRemarks, note, inputUnderCard, decision, remarkButton } = ctx;
  const inPrep = isInPreparation(state.doc);
  const progState = inPrep ? panelProgressState(b) : null;
  const tileMode = !inPrep && asTile && b.type === 'attachment' && !b.contents && !isNatureReading() && state.mode === 'bureau';
  const decided = !inPrep && b.status && b.status !== 'to_review';
  const undecided = inPrep || !blockChoices(b).length;
  const footer = [blockActions(b), undecided && state.mode !== 'mobile' ? remarkButton(b) : null].filter(Boolean);
  const actions = footer.length > 1 ? h('span', { class: 'trv-header-g' }, footer) : footer[0] || null;
  const ariaState = inPrep
    ? panelProgressView(b).label
    : ((blockSign(b, blockChoices(b)) || { label: '' }).label || (asksDecision(b) ? tp('trv.st_to_see') : '')).toLowerCase();
  const art = h('article', {
    class: `trv-card st-${statusClass(b.status || '')}${tileMode ? ' is-tile' : ''}${decided ? ' is-decided' : ''}${inPrep ? ` is-draft-panel prog-${progState}` : ''}${b.id === state.current && state.sectionHeader === null ? ' foc' : ''}${b.archived ? ' archive' : ''}`,
    dataset: { bloc: b.id, f: `c${b.id}` },
    tabindex: '-1',
    'aria-label': [tp('te.block_n', { id: b.id }), b.archived ? tp('core.palier_archive') : ariaState].filter(Boolean).join(', '),
  });
  if (tileMode) {
    const capText = (b.caption || (b.attachment && b.attachment.name) || `#${b.id}`).trim();
    const capRow = h('div', { class: 'trv-tile-cap' },
      h('span', { class: `trv-tile-title${captionCorrected(b) ? ' trv-corr-all' : ''}`, title: capText }, b.caption ? renderInline(b.caption) : capText),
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
        h('span', {}, `${authorName(b.author)} · ${when(b.modified_at || b.created_at)}`,
          b.archived ? ` · ${tp('core.palier_archive')}` : ''),
        actions),
    ].filter(Boolean));
  } else {
    art.append(...[
      previousVerdictAndDiff(b),
      blockBody(b),
      b.type === 'attachment' && b.caption ? h('div', { class: `trv-leg${captionCorrected(b) ? ' trv-corr-all' : ''}` }, renderInline(b.caption)) : null,
      underRemarks(b),
      ...(b.contents || []).map((c, i, all) => part(c, partRank(all, i))),
      h('div', { class: 'trv-meta' }, h('span', {}, `${authorName(b.author)} · ${when(b.modified_at || b.created_at)}`,
        b.archived ? ` · ${tp('core.palier_archive')}` : ''), actions),
      note(b), undecided ? null : decision(b), inputUnderCard(b),
    ].filter(Boolean));
  }
  art.addEventListener('click', (ev: MouseEvent) => {
    if ((ev.target as Element).closest('button, a, textarea, input, summary, th, .attachment-frame')) return;
    // Do not select card on click when text is selected so redraw does not clear it (#127).
    const s = getSelection();
    if (s && !s.isCollapsed) return;
    if ((ev.target as Element).closest('mark.trv-pas')) { openPassageDiscussion(Number(((ev.target as Element).closest('[data-bloc]') as HTMLElement).dataset.bloc)); return; }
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

function partOf(ctx: DeckCardCtx, b: DeckBlock, rank: import('./decks-fields-pure.ts').PartRank) {
  const { previousVerdictAndDiff, blockActions, blockBody, underRemarks, inputUnderCard, remarkButton } = ctx;
  const name = partCommentName(b, rank);
  const caption = b.type === 'attachment' && b.caption ? h('div', { class: `trv-leg${captionCorrected(b) ? ' trv-corr-all' : ''}` }, renderInline(b.caption)) : null;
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

function underRemarksOf(ctx: DeckCardCtx, b: DeckBlock) {
  const { state, brs, passageQuote, openBlockModal, draw, openSheet, center } = ctx;
  const phone = state.mode === 'mobile';
  // On mobile, show inline remarks only on panel parts lacking their own comment button.
  if (state.mode !== 'bureau' && !(phone && (state.oneAtATime || isContent(b)))) return null;
  const rs = b.remarks || [];
  const pendingIds = pendingRemarkIds(state.doc);
  const hasDraft = brs.has(b.id) && !state.oneAtATime && (phone || !state.openInputs.has(b.id));
  if (!rs.length && !hasDraft) return null;
  const shown = rs.slice(-2);
  const hiddenCount = Math.max(0, rs.length - shown.length);
  const items = shown.map((r) => {
    const a = remarkAuthor(r);
    const human = !!a && a.agent_type === IDENTITY_HUMAN;
    const unsent = human && pendingIds.has((r.id as number));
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
    x.addEventListener('click', (ev: MouseEvent) => {
      if ((ev.target as Element).closest('a')) return;
      ev.stopPropagation();
      openBlockModal(b.id);
    });
    return x;
  });
  if (hasDraft) {
    const d = h('button', { class: 'trv-rs-r humain draft-unsent', type: 'button', role: 'listitem' },
      h('span', { class: 'trv-rs-h' }, h('b', { text: tp('te.draft_cap') }), h('span', { class: 'trv-draft-tag', text: tp('te.not_noted_yet') })),
      h('span', { class: 'trv-rs-c', text: brs.read(b.id).replace(/\s+/g, ' ').trim() }));
    d.addEventListener('click', (ev: MouseEvent) => {
      ev.stopPropagation();
      if (phone) {
        state.target = b.id;
        state.composerSig = '';
        openSheet(true);
        return;
      }
      openFieldOf(state, brs, b.id);
      draw(true);
      const ta = (center.querySelector(`.trv-inline-ta[data-bloc="${b.id}"]`) as HTMLElement | null);
      if (ta) ta.focus({ preventScroll: true });
    });
    items.push(d);
  }
  if (hiddenCount > 0) {
    const more = h('button', { class: 'trv-rs-more', type: 'button', text: tn('te.more_remarks', hiddenCount) });
    more.addEventListener('click', (ev: MouseEvent) => { ev.stopPropagation(); openBlockModal(b.id); });
    items.push(more);
  }
  return h('div', { class: 'trv-rs', role: 'list', 'aria-label': tp('te.rem_on_block_aria', { id: b.id }) }, items);
}

function noteOf(ctx: DeckCardCtx, b: DeckBlock) {
  const { state } = ctx;
  const n = state.notes.get(b.id);
  return n ? h('div', { class: 'trv-note', role: 'alert', text: n }) : null;
}

function inputUnderCardOf(ctx: DeckCardCtx, b: DeckBlock) {
  const { state, docId, brs, passageQuote, draw, canWrite, pendingPassage, sendRemark, showRefusal, center } = ctx;
  if ((state.mode !== 'bureau' && !state.oneAtATime) || b.archived || !canWrite()) return null;
  const passage = pendingPassage(b.id);
  if (!state.oneAtATime && !state.openInputs.has(b.id)) return null;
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
  close.addEventListener('click', (ev: MouseEvent) => {
    ev.stopPropagation();
    state.openInputs.delete(b.id);
    if (passage) state.cardPassage = null;
    draw(true);
  });
  ok.addEventListener('click', async (ev: MouseEvent) => {
    ev.stopPropagation();
    const text = ta.value.trim();
    if (!text) { ta.focus(); return; }
    ok.disabled = true;
    clear(err);
    try {
      await noteRemark({ state, docId, brs, remark: sendRemark }, b.id, text, passage ? passage.anchor : null);
      state.openInputs.delete(b.id);
      if (passage && state.cardPassage === passage) state.cardPassage = null;
      draw(true);
    } catch (e) {
      ok.disabled = false;
      showRefusal(err, e);
    }
  });
  ta.addEventListener('keydown', (ev: KeyboardEvent) => {
    if (ev.key === 'Enter' && (ev.ctrlKey || ev.metaKey)) { ev.preventDefault(); ok.click(); }
    if (ev.key === 'Escape' && !ta.value.trim()) {
      ev.preventDefault(); ev.stopPropagation(); close.click();
      const rq = (center.querySelector(`[data-f="r${b.id}"]`) as HTMLElement | null);
      if (rq) rq.focus();
    }
  });
  const tooLong = passage && quoteTooLong(passage.anchor)
    ? h('p', { class: 'trv-pc-too-many', role: 'alert', text: tooLongLabel() }) : null;
  return h('div', { class: 'trv-inline-box' }, passageQuote(passage && passage.anchor, 300), tooLong, ta,
    h('div', { class: 'trv-inline-act' },
      h('span', { class: 'faint', text: asksDecision(b) ? tp('te.inline_quiet_redo') : tp('te.inline_quiet_read') }),
      state.oneAtATime && !passage ? null : close, ok),
    err);
}

export function openFieldOf(state: DeckDeps['state'], brs: DeckDeps['brs'], id: number) {
  const passage = state.cardPassage;
  state.openInputs = onlyOpenField(id);
  state.cardPassage = passage ? passageAfterOpening(passage, id, brs.read(passage.block)) : null;
}

function remarkButtonOf(ctx: DeckCardCtx, b: DeckBlock, name: string | null = null) {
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
      const ta = (center.querySelector(`.trv-inline-ta[data-bloc="${b.id}"]`) as HTMLElement | null);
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

function decisionOf(ctx: DeckCardCtx, b: DeckBlock, comment: boolean = true, name: string | null = null) {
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
    x.addEventListener('click', (ev: MouseEvent) => { choose(b.id, false); decide(b.id, s, false, ev.detail > 0); });
    return x;
  }), rq);
}

export function createDeckCard({
  sectionBody, renderedText, state, content, renders, isNatureReading, pill, previousVerdictAndDiff, blockActions, openPassageDiscussion, choose, brs, passageQuote, openBlockModal, draw, canWrite, pendingPassage, sendRemark, showRefusal, readOnlyReasonFor, center, openSheet, focusInput, decide, docId,
}: DeckCardArgs) {
  const ctx = ({ sectionBody, renderedText, state, content, renders, isNatureReading, pill, previousVerdictAndDiff, blockActions, openPassageDiscussion, choose, brs, passageQuote, openBlockModal, draw, canWrite, pendingPassage, sendRemark, showRefusal, readOnlyReasonFor, center, openSheet, focusInput, decide, docId } as DeckCardCtx);
  const blockBody: DeckDeps['blockBody'] = (b) => blockBodyOf(ctx, b);
  const blockTag: DeckCardCtx['blockTag'] = (b) => blockTagOf(ctx, b);
  const card: Forwarded = (b, asTile) => cardOf(ctx, b, asTile);
  const part: DeckCardCtx['part'] = (b, rank) => partOf(ctx, b, rank);
  const underRemarks: DeckCardCtx['underRemarks'] = (b) => underRemarksOf(ctx, b);
  const note: DeckDeps['note'] = (b) => noteOf(ctx, b);
  const inputUnderCard: DeckCardCtx['inputUnderCard'] = (b) => inputUnderCardOf(ctx, b);
  const remarkButton: DeckCardCtx['remarkButton'] = (b, name) => remarkButtonOf(ctx, b, name);
  const decision: DeckDeps['decision'] = (b) => (decisionOf(ctx, b) as HTMLElement);
  Object.assign(ctx, { blockBody, blockTag, card, part, underRemarks, note, inputUnderCard, remarkButton, decision });








  return { blockBody, card, note, decision };
}
