
import { doSessionName, h, HUMAN_TYPE, identText, sessionAddress,
  sessionStyle, tag, when } from '../core/core.ts';
import { formatAgentAddress } from '../participants/agent-address-pure.ts';
import { working } from '../activity/activity.ts';
import { isExternalAgent, shouldAppendOwner } from '../participants/agent-name-pure.ts';
import { attachmentEl } from '../attachments/attachments.ts';
import { displayOf, isStandaloneCarrier, messageFiles, noCarrierText } from '../attachments/attachments-pure.ts';
import { replyFileEl } from './reply-file.ts';
import { carriesHide } from '../documents/documents-pure.ts';
import { eventRendering } from '../events/events-pure.ts';
import { readableExcerpt } from '../for-you/for-you-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { participantOwnerLabel } from '../core/layout-pure.ts';
import { initials } from '../threads/one-to-one-thread-pure.ts';
import { longPress, reactButton, reactionsRow } from './reactions.ts';
import { canReact } from './reactions-pure.ts';
import { messageRenderSig } from './message-diff-pure.ts';
import { secretEl } from './secret.ts';
import { getCurrentUser } from '../shell/state.ts';
import { isSummaryFlipEligible, shouldCollapseRestoreScroll, shouldFlipOnKey } from './summary-flip-pure.ts';
import { seatSign } from '../structures/structure-sign.ts';
import { chevronDownIcon, chevronUpIcon, focusExpandIcon, openFocusSheet } from './summary-focus-sheet.ts';
import { questionOptionTexts, matchReplyOptions, isPureChoiceReply, pillDoc, evidenceEl, messageFilesEl, carrierCapsuleEl, requestOptionsEl, requestEachAnswersEl, stakesEl } from './messages-card-parts.ts';

export type Apiv3AgentIdentity = import('../../../tests/front/types/api.generated.js').Apiv3AgentIdentity;
export type ThreadLine = import('../events/events-shared-pure.ts').ThreadLine;

export type CardMessage = ThreadLine & {
  viewed_doc?: number, viewed_doc_title?: string, _local?: boolean, _localState?: string
};

export type CarriedFile = ReturnType<typeof import('../attachments/attachments-carrier-pure.ts').messageFiles>[number];

export type MessageActions = ReturnType<typeof import('./messages-actions.ts').createMessageActions>;
export type EventPills = ReturnType<typeof import('./messages-events.ts').createEventPills>;
export type MarkdownEngine = ReturnType<typeof import('./messages-markdown.ts').createMarkdownEngine>;
export type SummaryFlipStore = ReturnType<typeof import('./summary-flip-pure.ts').createSummaryFlipStore>;

export type CardDeps = {
  getMsgsById: () => Map<number, CardMessage>,
  summaryFlipStore: SummaryFlipStore,
  renderText: MarkdownEngine['renderText'],
  refNodes: MarkdownEngine['refNodes'],
  renderLazyBlocks: (root: Element) => void,
  pillEl: EventPills['pillEl'],
  actions: MessageActions
};

export type CardContext = CardDeps & {
  messageEl: (m: CardMessage, byId?: Map<number, CardMessage> | null, group?: CardMessage[] | null,
    withdrawal?: WithdrawalView | null) => HTMLElement
};

export type WithdrawalView = { depliee?: boolean, qui?: string | null, raison?: string | null } | null | undefined;

function authorName(a: Parameters<typeof doSessionName>[0]) { return doSessionName(a); }
function forName(p: Parameters<typeof doSessionName>[0]) { return doSessionName(p); }
function forTitle(p: Parameters<typeof sessionAddress>[0]) { return sessionAddress(p); }

function titleExternal(e: { name?: string | null, team?: string | null }) {
  const who = [e.name || '?', e.team].filter(Boolean).join(', ');
  return tp('msg.external_tip', { qui: who });
}

export function withdrawnOf(m: CardMessage) {
  return !!(m && m.removed_at);
}

export function deliveryEl(d: import('../../../tests/front/types/api.generated.js').Apiv3MessageDelivery | null | undefined) {
  if (!d) return null;
  const key = d.lu ? 'read' : !d.remis ? 'wait' : d.busy ? 'busy' : 'done';
  const state = tp(`msg.dlv_${key}`);
  const title = tp(`msg.dlv_${key}_tip`);
  return h('div', { class: 'msg-dlv' + (d.lu ? ' lu' : d.remis ? ' delivered' : ''),
    title, text: state });
}

function msgHead(m: CardMessage, deleteBtn?: HTMLElement | null) {
  const a = m.author;
  const human = a && a.agent_type === HUMAN_TYPE;
  const col = a && a.session_code ? sessionStyle(a.session_code, a.repo) : null;
  const showLentOwner = !human && a && (a.session_role || shouldAppendOwner(a));
  const lentOwner = showLentOwner ? participantOwnerLabel(a, null) : null;
  const titleText = a ? (human ? (a.handle || authorName(a))
    : [formatAgentAddress(a, { shortModel: false }) || sessionAddress(a), identText(a)].filter(Boolean).join('\n')) : null;
  const sign = human || !a ? null : seatSign(a, doSessionName(a), m.thread_id);
  return h('div', { class: sign?.classList.contains('st-named') ? 'msg-head st-seated' : 'msg-head' },
    h('div', { class: 'msg-who', title: titleText },
      col ? h('span', { class: 'sess-dot', style: col, 'aria-hidden': 'true' }) : null,
      human || !a || !a.session_code ? h('span', { class: 'msg-name', text: authorName(a) })
        : h('span', { class: 'msg-name', style: col, text: doSessionName(a) }),
      sign,
      lentOwner ? h('span', { class: 'msg-lent', text: tp('disp.lent_by', { qui: lentOwner }) }) : null,
      m.for ? h('span', { class: 'msg-for', title: forTitle(m.for),
        text: tp('msg.for_x', { nom: forName(m.for) }) }) : null,
      m.external && !human ? tag(tp('msg.external'), 'op externe', titleExternal(m.external)) : null,
      a && a.agent_type === 'guest' ? h('span', { class: 'msg-guest', text: tp('msg.guest'), title: tp('msg.guest_tip') }) : null,
      m.kind === 'request' ? tag(tp(withdrawnOf(m) ? 'msg.question_withdrawn' : 'msg.question'), 'qtag') : null),
    h('span', { class: 'msg-time', title: `#${m.id}`, text: when(m.created_at) }),
    deleteBtn || null);
}

function atName(name: string) {
  return name.startsWith('@') ? name : `@${name}`;
}

function replyLine(m: CardMessage, byId: Map<number, CardMessage>) {
  const parentId = (m.reply_to as number);
  const file = m.reply_to_file ? replyFileEl(m.thread_id, parentId, m.reply_to_file) : null;
  const t = byId.get(parentId);
  if (!t) return h('div', { class: 'msg-reply' }, tp('msg.reply_to_n', { n: m.reply_to }), file);
  const ex = readableExcerpt(t.content);
  const human = !!(t.author && t.author.agent_type === HUMAN_TYPE);
  const who = !human && t.author && t.author.session_code ? sessionStyle(t.author.session_code, t.author.repo) : null;
  return h('div', { class: 'msg-reply', title: `#${m.reply_to}` }, tp('msg.reply_to'),
    h('strong', { class: 'msg-reply-who' + (human ? ' humain' : ''), text: atName(authorName(t.author)), style: who }), tp('msg.colon'),
    h('span', { class: 'msg-reply-x', text: ex.length > 140 ? ex.slice(0, 139) + '…' : ex }), file);
}

function openFlipFocus(ctx: CardContext, m: CardMessage, bodyText: string, triggerEl: HTMLElement, flipEl: HTMLElement | null) {
  const a = m.author;
  const human = a && a.agent_type === HUMAN_TYPE;
  const authorLabel = authorName(a);
  const roleParts = !human && a ? [
    a.session_role && a.session_role !== authorLabel ? a.session_role : null,
    a.repo || null,
  ].filter(Boolean) : [];
  const roleLabel = roleParts.length ? roleParts.join(' · ') : null;
  const timeLabel = m.created_at ? `${when(m.created_at)} · #${m.id}` : `#${m.id}`;
  openFocusSheet({
    message: m,
    bodyText,
    renderText: ctx.renderText,
    renderLazyBlocks: ctx.renderLazyBlocks,
    authorLabel,
    roleLabel,
    timeLabel,
    canReply: ctx.actions.replyable(m),
    onReply: () => ctx.actions.triggerQuickReply(m),
    onQuote: (passage) => {
      window.dispatchEvent(new CustomEvent('odea:citer', {
        detail: { tid: m.thread_id, mid: m.id, message: m, passage, el: flipEl },
      }));
    },
    returnFocusEl: triggerEl || null,
  });
}

export type FlipState = { expanded: boolean, flipEl: HTMLElement | null, fullWrap: HTMLElement | null };

function fullFaceWrap(ctx: CardContext, m: CardMessage, bodyText: string, summaryText: string, flip: FlipState, collapse: () => void) {
  const barFocusBtn = h('button', {
    class: 'msg-acc-btn msg-focus-btn',
    type: 'button',
    title: tp('msg.focus_open_tip'),
    'aria-label': tp('msg.focus_open_tip'),
    onclick: (ev: Event) => {
      ev.stopPropagation();
      openFlipFocus(ctx, m, bodyText, barFocusBtn, flip.flipEl);
    },
  }, focusExpandIcon(), h('span', { text: tp('msg.focus_btn') }));

  const barCollapseBtn = h('button', {
    class: 'msg-acc-btn msg-acc-collapse',
    type: 'button',
    title: tp('msg.summary_flip_close_aria'),
    'aria-label': tp('msg.summary_flip_close_aria'),
    onclick: (ev: Event) => {
      ev.stopPropagation();
      collapse();
    },
  }, h('span', { text: tp('msg.summary_flip_close') }), chevronUpIcon());

  const stickyBar = h('div', { class: 'msg-acc-bar' },
    h('span', { class: 'msg-acc-hint' },
      h('span', { class: 'msg-flip-badge', text: tp('msg.summary_label') }),
      h('span', { class: 'msg-acc-summary-one', text: summaryText, title: summaryText })),
    h('span', { class: 'msg-acc-actions' }, barFocusBtn, barCollapseBtn));

  const fullFace = h('div', { class: 'msg-flip-face msg-flip-full msg-body' },
    ctx.renderText(bodyText));

  return h('div', { class: 'msg-acc-open' }, stickyBar, fullFace);
}

function collapseWithScroll(flipEl: HTMLElement, summaryToggleBtn: HTMLButtonElement, setExpandedState: (next: boolean) => void) {
  const anchor = flipEl.closest ? (flipEl.closest('.msg') || flipEl) : flipEl;
  const stream = flipEl.closest ? flipEl.closest('.thread-stream') : null;
  const cardTop = typeof anchor.getBoundingClientRect === 'function'
    ? anchor.getBoundingClientRect().top : null;
  const containerTop = stream && typeof stream.getBoundingClientRect === 'function'
    ? stream.getBoundingClientRect().top : 0;
  const needsScroll = shouldCollapseRestoreScroll(cardTop, containerTop);
  setExpandedState(false);
  if (needsScroll && typeof anchor.scrollIntoView === 'function') {
    const reduced = typeof window !== 'undefined'
      && typeof window.matchMedia === 'function'
      && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    anchor.scrollIntoView({ block: 'nearest', behavior: reduced ? 'auto' : 'smooth' });
  }
  if (typeof summaryToggleBtn.focus === 'function') {
    summaryToggleBtn.focus({ preventScroll: true });
  }
}

function summaryFlipEl(ctx: CardContext, m: CardMessage, bodyText: string) {
  const summaryText = (m.summary as string).trim();
  const flip: FlipState = { expanded: ctx.summaryFlipStore.isExpanded(m.id), flipEl: null, fullWrap: null };

  const summaryToggleBtn = h('button', {
    class: 'msg-summary-main',
    type: 'button',
    'aria-expanded': 'false',
    'aria-label': tp('msg.summary_flip_open_aria'),
  },
  h('span', { class: 'msg-flip-badge', text: tp('msg.summary_label') }),
  h('span', { class: 'msg-flip-cue' },
    h('span', { text: tp('msg.summary_flip_open') }),
    chevronDownIcon()));

  const summaryFocusBtn = h('button', {
    class: 'msg-focus-btn msg-summary-focus',
    type: 'button',
    title: tp('msg.focus_open_tip'),
    'aria-label': tp('msg.focus_open_tip'),
    onclick: (ev: Event) => {
      ev.stopPropagation();
      openFlipFocus(ctx, m, bodyText, summaryFocusBtn, flip.flipEl);
    },
  }, focusExpandIcon());

  const summaryFace = h('div', { class: 'msg-flip-face msg-flip-summary' },
    h('div', { class: 'msg-flip-summary-head' }, summaryToggleBtn, summaryFocusBtn),
    h('div', { class: 'msg-flip-summary-text', text: summaryText }));

  function setExpandedState(next: boolean) {
    const flipEl = (flip.flipEl as HTMLElement);
    if (flip.expanded === next) return;
    flip.expanded = ctx.summaryFlipStore.setExpanded(m.id, next);
    flipEl.classList.toggle('is-full', flip.expanded);
    flipEl.classList.toggle('is-summary', !flip.expanded);
    flipEl.setAttribute('aria-expanded', String(flip.expanded));
    flipEl.replaceChildren(flip.expanded ? fullWrapOf() : summaryFace);
    if (flip.expanded) ctx.renderLazyBlocks(flipEl);
  }

  function fullWrapOf() {
    if (!flip.fullWrap) {
      flip.fullWrap = fullFaceWrap(ctx, m, bodyText, summaryText, flip, () => {
        collapseWithScroll((flip.flipEl as HTMLElement), summaryToggleBtn, setExpandedState);
      });
    }
    return flip.fullWrap;
  }

  const flipEl = h('div', {
    class: 'msg-flip ' + (flip.expanded ? 'is-full' : 'is-summary'),
    'aria-expanded': String(flip.expanded),
  }, flip.expanded ? fullWrapOf() : summaryFace);
  flip.flipEl = flipEl;

  // Only collapsed summary cards flip on click; expanded body is never a click trap.
  flipEl.addEventListener('click', (ev: Event) => {
    if (flip.expanded) return;
    const selection = typeof window !== 'undefined' && typeof window.getSelection === 'function' ? window.getSelection() : null;
    if (selection && selection.toString().trim()) return;
    if (ev.target && (ev.target as Element).closest && (ev.target as Element).closest('.msg-focus-btn')) return;
    setExpandedState(true);
  });
  summaryFace.addEventListener('keydown', (ev: KeyboardEvent) => {
    if (flip.expanded || ev.target !== summaryToggleBtn) return;
    if (!shouldFlipOnKey(ev.key)) return;
    ev.preventDefault();
    setExpandedState(true);
  });

  return h('div', { class: 'msg-flip-stage' }, flipEl);
}

function pureChoiceEl(m: CardMessage, byId: Map<number, CardMessage>) {
  const parent = byId.get((m.reply_to as number));
  const optTexts = questionOptionTexts(parent) || [];
  const { matched } = matchReplyOptions(m.content, optTexts);
  const letters = [...matched].sort((a, b) => a - b).map((i) => String.fromCharCode(65 + i)).join(', ');
  const who = authorName(m.author);
  const fullText = String(m.content || '').trim();
  const shortText = fullText.length > 55 ? fullText.slice(0, 54) + '…' : fullText;
  const summary = letters ? `${who} — ✓ ${letters} · ${shortText}` : `${who} — ✓ ${shortText}`;
  const detail = h('div', { class: 'msg-sys-detail', hidden: true },
    h('div', { class: 'msg-sys-detail-x', text: fullText }));
  const detailBtn = fullText.length > 55 ? h('button', {
    class: 'msg-sys-link', type: 'button', 'aria-expanded': 'false', text: tp('msg.detail'),
    onclick: () => {
      detail.hidden = !detail.hidden;
      detailBtn.setAttribute('aria-expanded', String(!detail.hidden));
    },
  }) : null;
  return h('div', { class: 'msg-sys', dataset: { mid: m.id }, role: 'note' },
    h('span', { class: 'msg-sys-rang' },
      h('span', { class: 'msg-sys-pill' },
        h('span', { class: 'msg-sys-x', text: summary }),
        h('span', { class: 'msg-sys-t', text: when(m.created_at) }),
        detailBtn)),
    detail);
}

function cardDataAttrs(m: CardMessage, human: boolean): Record<string, string> {
  const dataAttrs: Record<string, string> = m._local ? { localId: String(m.id) } : { mid: String(m.id) };
  if (!human && m.author) {
    const bare = isExternalAgent(m.author)
      ? String(m.author.ref || m.author.name || '').toLowerCase()
      : String(m.author.name || (m.author.handle || '').split('@')[0] || '').toLowerCase();
    if (bare) dataAttrs.lentAgent = bare;
  }
  return dataAttrs;
}

function cardBodyEl(ctx: CardContext, m: CardMessage, carriedFiles: CarriedFile[], bodyText: string | null | undefined, flipEligible: boolean) {
  if (m.secret) return secretEl(m);
  if (flipEligible) return summaryFlipEl(ctx, m, (bodyText as string));
  if (m.attachment || carriedFiles.length) {
    return bodyText ? h('div', { class: 'msg-body' }, ctx.renderText(bodyText)) : null;
  }
  return h('div', { class: 'msg-body' }, ctx.renderText(m.content));
}

function deletedEl(m: CardMessage, parts: { cls: string, style: string | null | undefined, av: HTMLElement | null }) {
  return h('div', { class: parts.cls, style: parts.style, dataset: { mid: m.id } }, parts.av, msgHead(m),
    h('div', { class: 'msg-body msg-deleted',
      text: tp('msg.deleted_by', { qui: m.deleted_by || '—', quand: when(m.deleted_at), raison: m.deleted_reason || '' }) }));
}

function messageEl(ctx: CardContext, m: CardMessage, byId?: Map<number, CardMessage> | null, group?: CardMessage[] | null, withdrawal?: WithdrawalView): HTMLElement {
  byId = byId || ctx.getMsgsById();
  if (m.kind === 'system') return ctx.pillEl({ m, members: [m], rendering: eventRendering(m) });
  const human = !!(m.author && m.author.agent_type === HUMAN_TYPE);
  const mine = human && !m.author?.external;
  const col = m.author && m.author.session_code
    ? sessionStyle(m.author.session_code, m.author.repo) : null;
  const lentOwner = !human && m.author ? participantOwnerLabel(m.author, null) : null;
  const cls = 'msg ' + m.kind + (mine ? ' mine' : '') + (lentOwner ? ' msg-lent-agent' : '');
  const sid = m.author && m.author.session_id != null ? m.author.session_id : null;
  const av = mine ? null : h('span', { class: 'msg-av' + (working(sid) ? ' act-on' : ''), 'aria-hidden': 'true',
    dataset: sid != null ? { s: String(sid) } : null, text: initials(authorName(m.author)) });
  if (m.deleted) return deletedEl(m, { cls, style: col, av });
  const seen = !!m.hidden && ctx.actions.viewHidden(m.thread_id);
  if (m.hidden && !seen) return ctx.actions.hiddenLine(m);
  const withdrawn = withdrawnOf(m) && !(withdrawal && withdrawal.depliee);
  if (withdrawn) {
    if (ctx.actions.locallyHiddenQuestion(m)) return ctx.actions.hiddenQuestionLine(m);
    return ctx.actions.retreatCardEl(m, byId, withdrawal, { cls, style: col || undefined, av });
  }
  const del = m._local ? { bouton: null, panneau: null }
    : carriesHide(m) ? { bouton: ctx.actions.menuMessage(m, mine), panneau: null }
      : mine ? ctx.actions.deleteControl(m) : { bouton: null, panneau: null };
  const head = msgHead(m, del.bouton);
  const menuAnchor = del.bouton && del.bouton.parentNode === head ? del.bouton : null;
  if (canReact(m)) head.insertBefore(reactButton(m), menuAnchor);
  if (ctx.actions.replyable(m)) head.insertBefore(ctx.actions.quickReplyButton(m), menuAnchor);
  const dataAttrs = cardDataAttrs(m, human);
  const localStateEl = m._local && m._localState === 'envoi'
    ? h('div', { class: 'msg-dlv msg-dlv-local', text: tp('gs.sending_lower') })
    : null;
  if (isPureChoiceReply(m, byId)) return pureChoiceEl(m, byId);
  if (isStandaloneCarrier(m)) return carrierCapsuleEl(m);
  const carriedFiles = messageFiles(m);
  const useLargeLegacy = !!(m.attachment && displayOf(m) === 'large' && !m._mergedFiles
    && !(Array.isArray(m.files) && m.files.length > 1));
  const useFilesBelow = !useLargeLegacy && carriedFiles.length > 0;
  const bodyText = (m.attachment || carriedFiles.length) ? noCarrierText(m.content) : m.content;
  const flipEligible = isSummaryFlipEligible(m, { viewer: getCurrentUser(), bodyText, width: window.innerWidth });
  const el = h('div', { class: cls + (seen ? ' msg-masque-seen' : '') + (m._local ? ' msg-local' : ''), style: col, dataset: dataAttrs }, av, head,
    seen ? ctx.actions.hiddenHead(m) : null,
    m.reply_to ? replyLine(m, byId) : null,
    !flipEligible && m.summary ? h('div', { class: 'msg-summary' }, h('strong', { text: tp('msg.summary_colon') }), ctx.refNodes(m.summary)) : null,
    m.viewed_doc ? pillDoc(m) : null,
    useLargeLegacy ? attachmentEl(m) : null,
    cardBodyEl(ctx, m, carriedFiles, bodyText, flipEligible),
    useFilesBelow ? messageFilesEl(m, carriedFiles) : null,
    requestOptionsEl(m, byId, ctx.refNodes),
    requestEachAnswersEl(m, ctx.refNodes),
    stakesEl(m),
    reactionsRow(m),
    m._local ? localStateEl : (mine ? deliveryEl(m.delivery) : null),
    (m.evidence || []).map(evidenceEl),
    m.secret_like && m.secret_like.length ? h('div', { class: 'msg-secret',
      text: tp('msg.published_despite_guard', { secrets: m.secret_like.join(', ') }) }) : null,
    del.panneau);
  if (canReact(m)) {
    el.classList.add('rx-ok');
    longPress(el, m, ctx.actions.messageText(m));
  }
  if (group && group.length > 1) {
    el.dataset.groupe = group.map((x) => x.id).join(',');
    el.append(...group.slice(1).map((x) => h('span', { class: 'msg-ancre', dataset: { mid: x.id }, 'aria-hidden': 'true' })));
  }
  return el;
}

export function createMessageCardRenderer(deps: CardDeps) {
  const ctx: CardContext = {
    ...deps,
    messageEl: (m, byId, group, withdrawal) => {
      const el = messageEl(ctx, m, byId, group, withdrawal);
      if (el && el.dataset && m) el.dataset.renderSig = messageRenderSig(m);
      return el;
    },
  };
  return {
    messageEl: ctx.messageEl,
    msgHead,
    replyLine,
  };
}
