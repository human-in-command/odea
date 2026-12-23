/*
 * Odea v2 — messages-card.js:
 * Message bubble rendering (`messageEl`), headers, announcements, read-only question options,
 * reply excerpts, linked-document pills, delivery receipts, flippable summary cards, inline
 * file grids, standalone carrier capsules, and command evidence blocks.
 *
 * Native ES module, no build tool; wired by messages.js.
 */

import { api, clear, doSessionName, errorBox, h, HUMAN_TYPE, identText, sessionAddress,
  sessionStyle, tag, when } from '../core/core.js';
import { formatAgentAddress } from '../participants/agent-address-pure.js';
import { working } from '../activity/activity.js';
import { isExternalAgent, shouldAppendOwner } from '../participants/agent-name-pure.js';
import { attachmentEl } from '../attachments/attachments.js';
import { displayOf, isStandaloneCarrier, messageFiles, noCarrierText } from '../attachments/attachments-pure.js';
import { carriesHide } from '../documents/documents-pure.js';
import { eventRendering } from '../events/events-pure.js';
import { readableExcerpt } from '../for-you/for-you-pure.js';
import { tp } from '../i18n/i18n-pure.js';
import { participantOwnerLabel } from '../core/layout-pure.js';
import { initials } from '../threads/one-to-one-thread-pure.js';
import { longPress, reactButton, reactionsRow } from './reactions.js';
import { canReact } from './reactions-pure.js';
import { secretEl } from './secret.js';
import { getCurrentUser } from '../shell/state.js';
import { isSummaryFlipEligible, shouldCollapseRestoreScroll, shouldFlipOnKey } from './summary-flip-pure.js';
import { chevronDownIcon, chevronUpIcon, focusExpandIcon, openFocusSheet } from './summary-focus-sheet.js';
import { questionOptionTexts, matchReplyOptions, isPureChoiceReply, pillDoc, evidenceEl, messageFilesEl, carrierCapsuleEl, requestOptionsEl, stakesEl } from './messages-card-parts.js';

/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3AgentIdentity} Apiv3AgentIdentity */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3Announcement} Apiv3Announcement */
/** @typedef {import('../events/events-shared-pure.js').ThreadLine} ThreadLine */

/**
 * A message as the card reads it: a thread line of the page, plus the two local fields the
 * card reads that the contract does not declare (`viewed_doc`, `viewed_doc_title`), and the
 * `_local` marks of a message not yet sent. Read exactly as before.
 * @typedef {ThreadLine & {
 *   viewed_doc?: number, viewed_doc_title?: string, _local?: boolean, _localState?: string
 * }} CardMessage
 */

/**
 * A file a message carries, normalized by `messageFiles` (attachments-carrier-pure.js): its
 * `size` and `type` are the attachment helpers' names, whatever the page file sends.
 * @typedef {ReturnType<typeof import('../attachments/attachments-carrier-pure.js').messageFiles>[number]} CarriedFile
 */

/** @typedef {ReturnType<typeof import('./messages-actions.js').createMessageActions>} MessageActions */
/** @typedef {ReturnType<typeof import('./messages-events.js').createEventPills>} EventPills */
/** @typedef {ReturnType<typeof import('./messages-markdown.js').createMarkdownEngine>} MarkdownEngine */
/** @typedef {ReturnType<typeof import('./summary-flip-pure.js').createSummaryFlipStore>} SummaryFlipStore */

/**
 * What the card renderer needs from `messages.js`: the messages of the page, the summary flip
 * store, the markdown engine, the lazy renderers, the event pills and the message actions.
 * @typedef {{
 *   getMsgsById: () => Map<number, CardMessage>,
 *   summaryFlipStore: SummaryFlipStore,
 *   renderText: MarkdownEngine['renderText'],
 *   refNodes: MarkdownEngine['refNodes'],
 *   renderLazyBlocks: (root: Element) => void,
 *   pillEl: EventPills['pillEl'],
 *   actions: MessageActions
 * }} CardDeps
 */

/**
 * The card renderer bound to one page: `deps` plus the `messageEl` it re-renders with.
 * @typedef {CardDeps & {
 *   messageEl: (m: CardMessage, byId?: Map<number, CardMessage> | null, group?: CardMessage[] | null,
 *     withdrawal?: WithdrawalView | null) => HTMLElement
 * }} CardContext
 */

/**
 * The withdrawal of a card (`qui`: who withdrew it, `raison`: why), shown on the retreat line.
 * @typedef {{ depliee?: boolean, qui?: string | null, raison?: string | null } | null | undefined} WithdrawalView
 */

/** @param {Parameters<typeof doSessionName>[0]} a */
function authorName(a) { return doSessionName(a); }
/** @param {Parameters<typeof doSessionName>[0]} p */
function forName(p) { return doSessionName(p); }
/** @param {Parameters<typeof sessionAddress>[0]} p */
function forTitle(p) { return sessionAddress(p); }

/** @param {{ name?: string | null, team?: string | null }} e */
function titleExternal(e) {
  const who = [e.name || '?', e.team].filter(Boolean).join(', ');
  return tp('msg.external_tip', { qui: who });
}

/**
 * The `announcement` block of a request targeting the whole team, else null.
 * @param {CardMessage} m
 */
export function announcementOf(m) {
  return (m && m.request && m.request.announcement) || null;
}

/**
 * Is the request withdrawn by its author? The server's `removed_at` field.
 * @param {CardMessage} m
 */
export function withdrawnOf(m) {
  return !!(m && m.removed_at);
}

/**
 * The text of the state of an announcement: "to take", or "taken by <name>".
 * @param {Apiv3Announcement | null | undefined} a
 */
export function stateAnnouncement(a) {
  if (!a || a.state !== 'taken') return tp('msg.to_take');
  const who = /** @type {{ display_name?: string, session_id?: number | null, name?: string }} */ (a.taken_by || {});
  const name = who.display_name || (who.session_id != null ? doSessionName(who) : who.name);
  return tp('msg.taken_by', { nom: name || '?' });
}

/**
 * The discreet acknowledgement of a user message (pending, delivered, busy, read).
 * @param {import('../../../tests/front/types/api.generated.js').Apiv3MessageDelivery | null | undefined} d
 */
export function deliveryEl(d) {
  if (!d) return null;
  const key = d.lu ? 'read' : !d.remis ? 'wait' : d.busy ? 'busy' : 'done';
  const state = tp(`msg.dlv_${key}`);
  const title = tp(`msg.dlv_${key}_tip`);
  return h('div', { class: 'msg-dlv' + (d.lu ? ' lu' : d.remis ? ' delivered' : ''),
    title, text: state });
}

/**
 * The head of a message: its author, its addressee, its tags and its time.
 * @param {CardMessage} m
 * @param {HTMLElement | null} [deleteBtn]
 */
function msgHead(m, deleteBtn) {
  const a = m.author;
  const human = a && a.agent_type === HUMAN_TYPE;
  const col = a && a.session_code ? sessionStyle(a.session_code, a.repo) : null;
  const showLentOwner = !human && a && (a.session_role || shouldAppendOwner(a));
  const lentOwner = showLentOwner ? participantOwnerLabel(a, null) : null;
  const titleText = a ? (human ? (a.handle || authorName(a))
    : [formatAgentAddress(a, { shortModel: false }) || sessionAddress(a), identText(a)].filter(Boolean).join('\n')) : null;
  return h('div', { class: 'msg-head' },
    h('div', { class: 'msg-who', title: titleText },
      col ? h('span', { class: 'sess-dot', style: col, 'aria-hidden': 'true' }) : null,
      human || !a || !a.session_code ? h('span', { class: 'msg-name', text: authorName(a) })
        : h('span', { class: 'msg-name', style: col, text: doSessionName(a) }),
      lentOwner ? h('span', { class: 'msg-lent', text: tp('disp.lent_by', { qui: lentOwner }) }) : null,
      m.for ? h('span', { class: 'msg-for', title: forTitle(m.for),
        text: tp('msg.for_x', { nom: forName(m.for) }) }) : null,
      m.external && !human ? tag(tp('msg.external'), 'op externe', titleExternal(m.external)) : null,
      a && a.agent_type === 'guest' ? h('span', { class: 'msg-guest', text: tp('msg.guest'), title: tp('msg.guest_tip') }) : null,
      m.kind === 'request' ? (announcementOf(m)
        ? tag(tp(withdrawnOf(m) ? 'msg.announcement_withdrawn' : 'msg.announcement'), 'qtag annonce')
        : tag(tp(withdrawnOf(m) ? 'msg.question_withdrawn' : 'msg.question'), 'qtag')) : null),
    h('span', { class: 'msg-time', title: `#${m.id}`, text: when(m.created_at) }),
    deleteBtn || null);
}

/**
 * The line quoting the message a reply answers.
 * @param {CardMessage} m
 * @param {Map<number, CardMessage>} byId
 */
function replyLine(m, byId) {
  const t = byId.get(/** @type {number} */ (m.reply_to));
  if (!t) return h('div', { class: 'msg-reply' }, tp('msg.reply_to_n', { n: m.reply_to }));
  const ex = readableExcerpt(t.content);
  return h('div', { class: 'msg-reply', title: `#${m.reply_to}` }, tp('msg.reply_to'),
    h('strong', { text: authorName(t.author) }), tp('msg.colon'),
    h('span', { class: 'msg-reply-x', text: ex.length > 140 ? ex.slice(0, 139) + '…' : ex }));
}

/**
 * The announcement of a request to the whole team, with its take and release buttons.
 * @param {CardContext} ctx
 * @param {CardMessage} m
 */
function announcementEl(ctx, m) {
  const a = announcementOf(m);
  if (!a) return null;
  const team = (a.team && a.team.name) || tp('msg.the_team');
  const status = h('div', { class: 'msg-announcement-stat' });
  const action = (/** @type {string} */ filePath, /** @type {string} */ label) => {
    const b = h('button', { class: 'btn small', type: 'button', text: label });
    b.addEventListener('click', async () => {
      b.disabled = true;
      clear(status);
      try {
        // The action's announcement is nullable in the contract, while the message request declares
        // it optional: left untyped until the two types agree.
        const out = await api('POST', `/api/v3/ui/requests/${m.id}/${filePath}`);
        const fresh = { ...m, request: m.request && { ...m.request, announcement: out.announcement } };
        const msgsById = ctx.getMsgsById();
        msgsById.set(m.id, fresh);
        const old = document.querySelector(`.msg[data-mid="${m.id}"]`);
        if (old) old.replaceWith(ctx.messageEl(fresh, msgsById));
      } catch (e) {
        b.disabled = false;
        if (e.status !== 401) status.appendChild(errorBox(e));
      }
    });
    return b;
  };
  const taken = a.state === 'taken';
  return h('div', { class: 'msg-announcement' + (taken ? ' taken' : '') },
    h('span', { class: 'msg-annonce-x' },
      tp('msg.announcement_to_team', { equipe: team }),
      h('strong', { text: stateAnnouncement(a) })),
    !taken ? action('take', tp('msg.i_take')) : a.mine ? action('release', tp('msg.i_release')) : null,
    status);
}

/**
 * Opens the Focus reading sheet of a summary card.
 * @param {CardContext} ctx
 * @param {CardMessage} m
 * @param {string} bodyText
 * @param {HTMLElement} triggerEl
 * @param {HTMLElement | null} flipEl the card the sheet quotes from
 */
function openFlipFocus(ctx, m, bodyText, triggerEl, flipEl) {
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

/**
 * The state of a summary card: whether it shows its full text, and its two faces once built.
 * @typedef {{ expanded: boolean, flipEl: HTMLElement | null, fullWrap: HTMLElement | null }} FlipState
 */

/**
 * The expanded face of a summary card: a sticky bar with the summary, Focus and collapse
 * buttons, then the full text.
 * @param {CardContext} ctx
 * @param {CardMessage} m
 * @param {string} bodyText
 * @param {string} summaryText
 * @param {FlipState} flip
 * @param {() => void} collapse
 */
function fullFaceWrap(ctx, m, bodyText, summaryText, flip, collapse) {
  const barFocusBtn = h('button', {
    class: 'msg-acc-btn msg-focus-btn',
    type: 'button',
    title: tp('msg.focus_open_tip'),
    'aria-label': tp('msg.focus_open_tip'),
    onclick: (/** @type {Event} */ ev) => {
      ev.stopPropagation();
      openFlipFocus(ctx, m, bodyText, barFocusBtn, flip.flipEl);
    },
  }, focusExpandIcon(), h('span', { text: tp('msg.focus_btn') }));

  const barCollapseBtn = h('button', {
    class: 'msg-acc-btn msg-acc-collapse',
    type: 'button',
    title: tp('msg.summary_flip_close_aria'),
    'aria-label': tp('msg.summary_flip_close_aria'),
    onclick: (/** @type {Event} */ ev) => {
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

/**
 * Collapses a summary card back to its summary, keeping the reader's place on screen.
 * @param {HTMLElement} flipEl
 * @param {HTMLButtonElement} summaryToggleBtn
 * @param {(next: boolean) => void} setExpandedState
 */
function collapseWithScroll(flipEl, summaryToggleBtn, setExpandedState) {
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

/**
 * A long message with a summary: the summary card flips to the full text on click, and back.
 * @param {CardContext} ctx
 * @param {CardMessage} m
 * @param {string} bodyText
 */
function summaryFlipEl(ctx, m, bodyText) {
  // Only eligible cards are flipped, and eligibility requires a summary string (summary-flip-pure).
  const summaryText = /** @type {string} */ (m.summary).trim();
  /** @type {FlipState} */
  const flip = { expanded: ctx.summaryFlipStore.isExpanded(m.id), flipEl: null, fullWrap: null };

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
    onclick: (/** @type {Event} */ ev) => {
      ev.stopPropagation();
      openFlipFocus(ctx, m, bodyText, summaryFocusBtn, flip.flipEl);
    },
  }, focusExpandIcon());

  const summaryFace = h('div', { class: 'msg-flip-face msg-flip-summary' },
    h('div', { class: 'msg-flip-summary-head' }, summaryToggleBtn, summaryFocusBtn),
    h('div', { class: 'msg-flip-summary-text', text: summaryText }));

  /** @param {boolean} next */
  function setExpandedState(next) {
    const flipEl = /** @type {HTMLElement} */ (flip.flipEl);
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
        collapseWithScroll(/** @type {HTMLElement} */ (flip.flipEl), summaryToggleBtn, setExpandedState);
      });
    }
    return flip.fullWrap;
  }

  const flipEl = h('div', {
    class: 'msg-flip ' + (flip.expanded ? 'is-full' : 'is-summary'),
    'aria-expanded': String(flip.expanded),
  }, flip.expanded ? fullWrapOf() : summaryFace);
  flip.flipEl = flipEl;

  // Only the collapsed summary card opens on click; the expanded body is NEVER a click trap.
  flipEl.addEventListener('click', (/** @type {Event} */ ev) => {
    if (flip.expanded) return;
    const selection = typeof window !== 'undefined' && typeof window.getSelection === 'function' ? window.getSelection() : null;
    if (selection && selection.toString().trim()) return;
    if (ev.target && /** @type {Element} */ (ev.target).closest && /** @type {Element} */ (ev.target).closest('.msg-focus-btn')) return;
    setExpandedState(true);
  });
  summaryFace.addEventListener('keydown', (/** @type {KeyboardEvent} */ ev) => {
    if (flip.expanded || ev.target !== summaryToggleBtn) return;
    if (!shouldFlipOnKey(ev.key)) return;
    ev.preventDefault();
    setExpandedState(true);
  });

  return h('div', { class: 'msg-flip-stage' }, flipEl);
}

/**
 * The pure answer of a reply: a discreet line with the option it picked, and its full text
 * on demand.
 * @param {CardMessage} m
 * @param {Map<number, CardMessage>} byId
 */
function pureChoiceEl(m, byId) {
  const parent = byId.get(/** @type {number} */ (m.reply_to));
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

/**
 * The attributes that tie a card to its message: `mid`, or `localId` for a message not yet
 * sent, and `lentAgent` for the bare name of an agent author.
 * @param {CardMessage} m
 * @param {boolean} human
 * @returns {Record<string, string>}
 */
function cardDataAttrs(m, human) {
  /** @type {Record<string, string>} */
  const dataAttrs = m._local ? { localId: String(m.id) } : { mid: String(m.id) };
  if (!human && m.author) {
    const bare = isExternalAgent(m.author)
      ? String(m.author.ref || m.author.name || '').toLowerCase()
      : String(m.author.name || (m.author.handle || '').split('@')[0] || '').toLowerCase();
    if (bare) dataAttrs.lentAgent = bare;
  }
  return dataAttrs;
}

/**
 * The body of a card with files or a summary: the text (or its summary card) and the files.
 * @param {CardContext} ctx
 * @param {CardMessage} m
 * @param {CarriedFile[]} carriedFiles
 * @param {string | null | undefined} bodyText
 * @param {boolean} flipEligible
 */
function cardBodyEl(ctx, m, carriedFiles, bodyText, flipEligible) {
  if (m.secret) return secretEl(m);
  if (flipEligible) return summaryFlipEl(ctx, m, /** @type {string} */ (bodyText));
  if (m.attachment || carriedFiles.length) {
    return bodyText ? h('div', { class: 'msg-body' }, ctx.renderText(bodyText)) : null;
  }
  return h('div', { class: 'msg-body' }, ctx.renderText(m.content));
}

/**
 * The deleted placeholder of a message.
 * @param {CardMessage} m
 * @param {{ cls: string, style: string | null | undefined, av: HTMLElement | null }} parts
 */
function deletedEl(m, parts) {
  return h('div', { class: parts.cls, style: parts.style, dataset: { mid: m.id } }, parts.av, msgHead(m),
    h('div', { class: 'msg-body msg-deleted',
      text: tp('msg.deleted_by', { qui: m.deleted_by || '—', quand: when(m.deleted_at), raison: m.deleted_reason || '' }) }));
}

/**
 * Builds one message card: its head, its body, its questions, its receipts and its controls.
 * @param {CardContext} ctx
 * @param {CardMessage} m
 * @param {Map<number, CardMessage> | null} [byId]
 * @param {CardMessage[] | null} [group] the messages merged into this line, when several
 * @param {WithdrawalView} [withdrawal]
 * @returns {HTMLElement}
 */
function messageEl(ctx, m, byId, group, withdrawal) {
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
    announcementEl(ctx, m),
    requestOptionsEl(m, byId, ctx.refNodes),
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

/**
 * Builds the message card renderer (`messageEl`, `msgHead`, `replyLine`) bound to a
 * `messages.js` instance.
 * @param {CardDeps} deps
 */
export function createMessageCardRenderer(deps) {
  /** @type {CardContext} */
  const ctx = {
    ...deps,
    messageEl: (m, byId, group, withdrawal) => messageEl(ctx, m, byId, group, withdrawal),
  };
  return {
    messageEl: ctx.messageEl,
    msgHead,
    replyLine,
  };
}
