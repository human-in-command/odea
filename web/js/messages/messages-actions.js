/*
 * Odea v2 — messages-actions.js:
 * Per-message menus (`menuPoints`), permanent erasure dialog (`eraseWindow`), message
 * hiding/unhiding, legacy delete confirmation, withdrawn-question reduced cards, and
 * quick-reply controls.
 *
 * Native ES module, no build tool; wired by messages.js.
 */

import { $$, api, clear, copyNotice, copyText, errorBox, h, when } from '../core/core.js';
import { openDialog } from '../core/dialog.js';
import { bindMenu, fillMenuItems } from '../core/menu.js';
import { noCarrierText } from '../attachments/attachments-pure.js';
import { CAUSE_MAX, eraseBody, erasePath, eraseRefusal, eraseText, erasureCause, hiddenLabel,
  hidePath, hiderName } from '../documents/documents-pure.js';
import { tp } from '../i18n/i18n-pure.js';
import { textToCopy } from '../composer/markdown-pure.js';
import { canQuickReply } from '../composer/quote-pure.js';
import { openPalette } from './reactions.js';
import { canReact } from './reactions-pure.js';

/**
 * A message as the actions read it: a thread line of the page (the contract's shape, see
 * `ThreadLine`), plus the local fields of a message not yet sent.
 * @typedef {import('../events/events-shared-pure.js').ThreadLine & {
 *   _local?: boolean, _localState?: string, viewed_doc?: number, removal_reason?: string
 * }} Msg
 */

/**
 * A line of a `menuPoints` menu: `libelle` its label, `titre` its tip, `agir` its action;
 * `danger` puts it at the bottom, after a line.
 * @typedef {{ libelle: string, titre?: string, agir: () => unknown, danger?: boolean }} MenuItem
 */

/**
 * What the actions use from the message list (`messages.js`): the messages of the page, and
 * how a message, its reply line and its elements are drawn.
 * @typedef {{
 *   getMsgsById: () => Map<number, Msg>,
 *   authorName: (author: unknown) => string,
 *   msgHead: (m: Msg) => HTMLElement,
 *   replyLine: (m: Msg, byId: Map<number, Msg>) => HTMLElement,
 *   refNodes: (text: string) => unknown,
 *   renderMessageEl: (m: Msg, byId: Map<number, Msg>, group?: Msg[] | null, withdrawal?: { depliee?: boolean, qui?: string | null, raison?: string | null } | null) => HTMLElement,
 *   renderElementsOf: (list: Msg[], byId: Map<number, Msg>) => Node[],
 *   renderLazyBlocks: (el: Element) => void
 * }} ActionsDeps
 */

/**
 * The state the actions share, per page: the threads whose hidden messages are shown, the
 * messages hidden here, the viewer's participation and open threads.
 * @typedef {{
 *   deps: ActionsDeps, seenHidden: Set<number>, hereHidden: Set<number>,
 *   participationList: Map<number, boolean>, openThreads: Map<number, boolean>
 * }} ActionsState
 */

const HIDDEN_Q = 'odea.questionsRetireesMasquees';

/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3MessageHiddenResponse} Apiv3MessageHiddenResponse */

/** @returns {number[]} */
function hiddenQuestions() {
  try { return JSON.parse(localStorage.getItem(HIDDEN_Q) || '[]') || []; }
  catch (e) { return []; }
}

/**
 * @param {number} id
 * @param {boolean} yes
 */
function setQuestionHidden(id, yes) {
  const l = hiddenQuestions().filter((x) => x !== id);
  try {
    if (yes) l.push(id);
    localStorage.setItem(HIDDEN_Q, JSON.stringify(l));
  } catch (e) { /* in memory */ }
}

/**
 * The text copied by "Copy the text": the Markdown source, without the agents line of an
 * attachment; '' for a secret.
 * @param {Msg} m
 * @returns {string}
 */
export function messageText(m) {
  return textToCopy(m, m.attachment ? noCarrierText(m.content) : m.content);
}

/**
 * A discreet `...` menu: `items` { libelle, titre, agir, danger }; the `danger` actions go at
 * the bottom, after a line. Shared with the file grid (documents-screen.js).
 * @param {MenuItem[]} items
 * @param {string} tagLabel
 * @returns {HTMLElement}
 */
export function menuPoints(items, tagLabel) {
  const pop = h('div', { class: 'menu-pop msg-menu-pop', role: 'menu', hidden: true });
  const b = h('button', { class: 'msg-menu-b', type: 'button', text: '⋯', title: tagLabel,
    'aria-label': tagLabel, 'aria-haspopup': 'menu', 'aria-expanded': 'false' });
  const clean = items.filter((x) => !x.danger);
  const reds = items.filter((x) => x.danger);
  /** @type {Array<{ label: string, title: string | null, danger?: boolean, onSelect: () => unknown } | '-'>} */
  const mapped = clean.map((x) => ({ label: x.libelle, title: x.titre || null, onSelect: x.agir }));
  if (clean.length && reds.length) mapped.push('-');
  for (const x of reds) mapped.push({ label: x.libelle, title: x.titre || null, danger: true, onSelect: x.agir });
  fillMenuItems(pop, mapped, { itemClass: 'menu-item', separatorClass: 'menu-sep' });
  bindMenu({
    trigger: b,
    panel: pop,
    label: tagLabel,
    outsideIgnore: '.msg-menu',
  });
  return h('span', { class: 'msg-menu' }, b, pop);
}

/**
 * The "Erase permanently..." window (message, attachment, document): says it is irreversible
 * and reserved for secrets; the reason is mandatory, the button stays inactive without it.
 * `apres(response)` once erased.
 * @param {{ genre: string, nom: string, chemin: string, apres: (out: unknown) => void, rangeable: boolean }} options
 */
export function eraseWindow({ genre: kind, nom: name, chemin: filePath, apres: after, rangeable: fileable }) {
  const tx = eraseText(kind, name, fileable);
  const cause = h('textarea', { rows: '3', maxlength: String(CAUSE_MAX), required: true,
    placeholder: tp('msg.erase_ph') });
  const err = h('p', { class: 'eff-err', role: 'alert', hidden: true });
  const no = h('button', { class: 'btn', type: 'button', text: tp('common.cancel') });
  const yes = h('button', { class: 'btn danger', type: 'submit', text: tp('msg.erase'), disabled: true });
  const title = h('h2', { id: 'eff-titre', text: tx.titre });
  const win = h('form', { class: 'eff-fen' },
    title, h('p', { class: 'eff-notice', text: tx.avis }),
    h('label', { class: 'eff-l' }, h('span', { text: tp('msg.reason_required') }), cause),
    err, h('div', { class: 'eff-a' }, no, yes));
  /** @param {string | null} [t] */
  const say = (t) => { err.textContent = t || ''; err.hidden = !t; };
  const dlg = openDialog({
    role: 'dialog',
    modal: true,
    labelledBy: 'eff-titre',
    backdropClass: 'eff-veil',
    panelEl: win,
    initialFocus: () => cause,
  });
  cause.addEventListener('input', () => { yes.disabled = !erasureCause(cause.value); say(''); });
  no.addEventListener('click', () => dlg.close({ restoreFocus: true, reason: 'cancel' }));
  win.addEventListener('submit', async (/** @type {Event} */ ev) => {
    ev.preventDefault();
    const r = erasureCause(cause.value);
    if (!r) { say(eraseRefusal({ status: 422, body: { error: 'reason_required' } })); cause.focus(); return; }
    yes.disabled = true;
    say('');
    try {
      const out = await api('POST', filePath, eraseBody(kind, r));
      dlg.close({ restoreFocus: true, reason: 'submit' });
      after(out);
    } catch (e) {
      yes.disabled = false;
      if (e.status === 401) return;
      say(eraseRefusal(e) || (e.body && e.body.why) || e.message || 'Erreur.');
    }
  });
}

/**
 * Builds per-instance message visibility, quick-reply, withdrawal, delete, and menu helpers.
 * @param {ActionsDeps} deps
 */
export function createMessageActions(deps) {
  /** @type {ActionsState} */
  const A = {
    deps,
    seenHidden: new Set(),
    hereHidden: new Set(),
    participationList: new Map(),
    openThreads: new Map(),
  };
  return {
    viewHidden: (/** @type {number} */ tid) => viewHidden(A, tid),
    hiddenParam: (/** @type {number} */ tid) => hiddenParam(A, tid),
    recordParticipation: (/** @type {number} */ tid, /** @type {unknown} */ yes, /** @type {boolean} */ open = false) =>
      recordParticipation(A, tid, yes, open),
    replyable: (/** @type {Msg} */ m) => replyable(A, m),
    triggerQuickReply: (/** @type {Msg} */ m) => triggerQuickReply(m),
    quickReplyButton: (/** @type {Msg} */ m) => quickReplyButton(A, m),
    locallyHiddenQuestion: (/** @type {Msg} */ m) => hiddenQuestions().includes(m.id),
    retreatCardEl: (/** @type {Msg} */ m, /** @type {Map<number, Msg>} */ byId, /** @type {{ qui?: string | null, raison?: string | null } | null | undefined} */ withdrawal,
      /** @type {{ cls: string, style?: string, av: unknown }} */ { cls, style, av }) =>
      retreatCardEl(A, m, byId, withdrawal, { cls, style, av }),
    hiddenQuestionLine: (/** @type {Msg} */ m) => hiddenQuestionLine(A, m),
    deleteControl: (/** @type {Msg} */ m) => deleteControl(A, m),
    hiddenLine: (/** @type {Msg} */ m) => hiddenLine(A, m),
    hiddenHead: (/** @type {Msg} */ m) => hiddenHead(A, m),
    menuMessage: (/** @type {Msg} */ m, /** @type {boolean} */ human) => menuMessage(A, m, human),
    messageText,
  };
}

/**
 * @param {ActionsState} A
 * @param {number} tid
 * @returns {boolean}
 */
function viewHidden(A, tid) { return A.seenHidden.has(tid); }

/**
 * @param {ActionsState} A
 * @param {number} tid
 * @returns {string}
 */
function hiddenParam(A, tid) { return A.seenHidden.has(tid) ? '&hidden=true' : ''; }

/**
 * Shows or hides the hidden messages of a thread.
 * @param {ActionsState} A
 * @param {number} tid
 */
function toggleHidden(A, tid) {
  if (A.seenHidden.has(tid)) A.seenHidden.delete(tid); else A.seenHidden.add(tid);
  window.dispatchEvent(new CustomEvent('odea:masques', { detail: { tid } }));
}

/**
 * @param {ActionsState} A
 * @param {number} tid
 * @param {unknown} yes
 * @param {boolean} [open]
 */
function recordParticipation(A, tid, yes, open = false) {
  A.participationList.set(tid, !!yes);
  A.openThreads.set(tid, !!open);
}

/**
 * @param {ActionsState} A
 * @param {Msg} m
 * @returns {boolean}
 */
function replyable(A, m) {
  return canQuickReply(m, {
    participating: A.participationList.get(m && m.thread_id) === true,
    open: A.openThreads.get(m && m.thread_id) === true,
  });
}

/**
 * @param {Msg} m
 */
function triggerQuickReply(m) {
  window.dispatchEvent(new CustomEvent('odea:repondre-message', { detail: { tid: m.thread_id, message: m } }));
}

/**
 * @param {ActionsState} A
 * @param {Msg} m
 * @returns {HTMLElement}
 */
function quickReplyButton(A, m) {
  const who = A.deps.authorName(m.author);
  const tip = tp('msg.reply_tip', { nom: who });
  const b = h('button', {
    class: 'msg-reply-b',
    type: 'button',
    text: '↩',
    title: tip,
    'aria-label': tip,
  });
  b.addEventListener('click', (/** @type {Event} */ ev) => {
    ev.stopPropagation();
    triggerQuickReply(m);
  });
  return b;
}

/**
 * The line that stands for a withdrawn question the viewer has hidden.
 * @param {ActionsState} A
 * @param {Msg} m
 * @returns {HTMLElement}
 */
function hiddenQuestionLine(A, m) {
  const el = h('div', { class: 'q-hidden', role: 'note', dataset: { mid: m.id } },
    h('span', { class: 'q-hidden-x', text: tp('msg.withdrawn_hidden') }),
    h('button', { class: 'msg-sys-link', type: 'button', text: tp('msg.show'),
      title: tp('msg.show_tip') }));
  const [show] = $$('.msg-sys-link', el);
  show.addEventListener('click', () => {
    setQuestionHidden(m.id, false);
    el.replaceWith(A.deps.renderMessageEl(m, A.deps.getMsgsById()));
  });
  return el;
}

/**
 * The zone under a withdrawn question: who withdrew it, when, why, and the two links.
 * @param {ActionsState} A
 * @param {Msg} m
 * @param {{ qui?: string | null, raison?: string | null } | null | undefined} withdrawal
 * @returns {HTMLElement}
 */
function withdrawalZoneEl(A, m, withdrawal) {
  const who = withdrawal && withdrawal.qui ? withdrawal.qui : null;
  const cause = (withdrawal && withdrawal.raison) || m.removal_reason || null;
  const el = h('div', { class: 'msg-withdrawal', role: 'note' },
    h('span', { class: 'msg-withdrawal-x' },
      who ? [tp('msg.withdrawn_by'), h('strong', { text: who })] : tp('msg.question_withdrawn'),
      tp('msg.at_x', { quand: when(m.removed_at) }),
      cause ? h('span', { class: 'msg-withdrawal-cause', text: ` — ${cause}` }) : null),
    h('span', { class: 'msg-withdrawal-l' },
      h('button', { class: 'msg-sys-link', type: 'button', text: tp('msg.unfold_question'),
        title: tp('msg.unfold_question_tip') }),
      ' · ',
      h('button', { class: 'msg-sys-link msg-retrait-masquer', type: 'button', text: tp('msg.hide'),
        title: tp('msg.hide_tip') })));
  const [expand, hideBtn] = $$('.msg-sys-link', el);
  expand.addEventListener('click', () => {
    const card = el.closest('.msg');
    if (!card) return;
    const whole = A.deps.renderMessageEl(m, A.deps.getMsgsById(), null, { depliee: true });
    card.replaceWith(whole);
    A.deps.renderLazyBlocks(whole);
  });
  hideBtn.addEventListener('click', () => {
    setQuestionHidden(m.id, true);
    const card = el.closest('.msg');
    if (card) card.replaceWith(hiddenQuestionLine(A, m));
  });
  return el;
}

/**
 * The reduced card of a withdrawn question.
 * @param {ActionsState} A
 * @param {Msg} m
 * @param {Map<number, Msg>} byId
 * @param {{ qui?: string | null, raison?: string | null } | null | undefined} withdrawal
 * @param {{ cls: string, style?: string, av: unknown }} parts
 * @returns {HTMLElement}
 */
function retreatCardEl(A, m, byId, withdrawal, { cls, style, av }) {
  return h('div', { class: `${cls} retiree`, style, dataset: { mid: m.id } }, av, A.deps.msgHead(m),
    m.reply_to ? A.deps.replyLine(m, byId) : null,
    m.summary ? h('div', { class: 'msg-summary' }, h('strong', { text: tp('msg.summary_colon') }), A.deps.refNodes(m.summary)) : null,
    withdrawalZoneEl(A, m, withdrawal));
}

/**
 * The legacy delete control of a question: a button that opens a confirmation with a reason.
 * @param {ActionsState} A
 * @param {Msg} m
 * @returns {{ bouton: HTMLElement, panneau: HTMLElement }}
 */
function deleteControl(A, m) {
  const start = String(m.content || '').replace(/\s+/g, ' ').trim();
  const excerpt = start.length > 80 ? start.slice(0, 79) + '…' : start;
  const status = h('div', { class: 'faint msg-del-stat' });
  const cause = h('input', { class: 'msg-del-cause', type: 'text', maxlength: '500',
    placeholder: tp('msg.reason_ph') });
  const btnOk = h('button', { class: 'btn danger small', type: 'button', text: tp('msg.delete') });
  const cancelBtn = h('button', { class: 'btn small', type: 'button', text: tp('common.cancel'),
    onclick: () => { panel.hidden = true; clear(status); cause.value = ''; } });
  const panel = h('div', { class: 'confirm msg-del-confirm', hidden: true },
    h('div', { class: 'faint', text: tp(excerpt ? 'msg.delete_with_excerpt' : 'msg.delete_question', { extrait: tp('ev.quoted', { texte: excerpt }) }) }),
    cause,
    h('div', { class: 'actions' }, btnOk, cancelBtn),
    status);
  btnOk.addEventListener('click', async () => {
    btnOk.disabled = true;
    try {
      const q = cause.value.trim() ? `?reason=${encodeURIComponent(cause.value.trim())}` : '';
      // The DELETE route is the hide route (HandleDeleteOrHideMessage): it answers a partial
      // hidden-response, which deleteControl shows on its own, while hide() merges it into the
      // message. The generated type describes the partial answer, not the message stored here:
      // left untyped until that route's answer is settled.
      const out = await api('DELETE', `/api/v3/threads/${m.thread_id}/messages/${m.id}${q}`);
      const msgsById = A.deps.getMsgsById();
      msgsById.set(out.id, out);
      const old = document.querySelector(`.msg[data-mid="${out.id}"]`);
      if (old) old.replaceWith(A.deps.renderMessageEl(out, msgsById));
    } catch (e) {
      btnOk.disabled = false;
      if (e.status !== 401) clear(status).appendChild(errorBox(e));
    }
  });
  const button = h('button', { class: 'msg-del-btn', type: 'button', text: tp('msg.delete_lower'),
    title: tp('msg.delete_this_tip'), onclick: () => { panel.hidden = false; } });
  return { bouton: button, panneau: panel };
}

/**
 * Redraws every place a message is shown, with its current state.
 * @param {ActionsState} A
 * @param {Msg} m
 */
function replaceMessage(A, m) {
  const msgsById = A.deps.getMsgsById();
  msgsById.set(m.id, m);
  for (const old of document.querySelectorAll(`[data-mid="${m.id}"]`)) {
    if (!old.isConnected || !old.closest('.messages')) continue;
    // closest() returns Element | null; the line is used as an HTMLElement (dataset, replaceWith).
    const line = /** @type {HTMLElement | null} */ (old.closest('[data-groupe]'));
    if (line) {
      // dataset values are typed string | undefined; the matched line always carries data-groupe.
      const next = /** @type {string} */ (line.dataset.groupe).split(',').map((id) => msgsById.get(Number(id))).filter(Boolean);
      // filter(Boolean) does not narrow away undefined from msgsById.get, so the list is asserted to Msg[].
      line.replaceWith(...A.deps.renderElementsOf(/** @type {Msg[]} */ (next), msgsById));
    } else old.replaceWith(A.deps.renderMessageEl(m, msgsById));
  }
}

/**
 * Shows a refusal under the message it concerns (not for an expired session).
 * @param {Msg} m
 * @param {{ status?: number }} e
 */
function sayRefusal(m, e) {
  const el = document.querySelector(`.messages [data-mid="${m.id}"]`);
  if (!el || e.status === 401) return;
  const old = el.querySelector(':scope > .msg-action-err');
  if (old) old.remove();
  el.appendChild(h('div', { class: 'msg-action-err' }, errorBox(e)));
}

/**
 * Hides a message for this viewer (or restores it).
 * @param {ActionsState} A
 * @param {Msg} m
 * @param {boolean} yes
 */
async function hide(A, m, yes) {
  try {
    /** @type {Apiv3MessageHiddenResponse} */
    const out = await api('POST', hidePath(m.thread_id, m.id, yes));
    if (yes) A.hereHidden.add(m.id); else A.hereHidden.delete(m.id);
    replaceMessage(A, { ...m, ...out, thread_id: m.thread_id });
  } catch (e) {
    sayRefusal(m, e);
  }
}

/**
 * The name of whoever hid a message.
 * @param {ActionsState} A
 * @param {Msg} m
 * @returns {string}
 */
function hider(A, m) {
  // m.author is either a handle record or a plain name, as the message carries it; both forms are read below.
  const author = /** @type {{ handle?: string } | string | null | undefined} */ (m.author);
  const authorHandle = author && typeof author === 'object'
    ? author.handle
    : (typeof author === 'string' ? author : '');
  return hiderName(m.hidden_by, authorHandle, m.author ? A.deps.authorName(m.author) : '');
}

/**
 * The line that stands for a hidden message, with its restore when it was hidden here.
 * @param {ActionsState} A
 * @param {Msg} m
 * @returns {HTMLElement}
 */
function hiddenLine(A, m) {
  const cancel = A.hereHidden.has(m.id)
    ? h('button', { class: 'msg-masque-b', type: 'button', text: tp('common.cancel'), title: tp('msg.restore_tip'),
      onclick: () => hide(A, m, false) }) : null;
  return h('div', { class: 'msg-masque', role: 'note', dataset: { mid: m.id } },
    h('span', { class: 'msg-masque-x', text: hiddenLabel(hider(A, m), m.hidden_at ? when(m.hidden_at) : '') }),
    cancel,
    h('button', { class: 'msg-masque-b msg-masque-view', type: 'button', text: tp('msg.show_hidden'),
      title: tp('msg.show_hidden_tip'), onclick: () => toggleHidden(A, m.thread_id) }));
}

/**
 * The head of the shown hidden messages of a thread.
 * @param {ActionsState} A
 * @param {Msg} m
 * @returns {HTMLElement}
 */
function hiddenHead(A, m) {
  return h('div', { class: 'msg-masque-head' },
    h('span', { text: hiddenLabel(hider(A, m), m.hidden_at ? when(m.hidden_at) : '') }),
    h('button', { class: 'msg-masque-b msg-masque-view', type: 'button', text: tp('msg.hide_hidden'),
      onclick: () => toggleHidden(A, m.thread_id) }));
}

/**
 * The `...` menu of a message: reply, react, copy, hide, erase, as far as they apply.
 * @param {ActionsState} A
 * @param {Msg} m
 * @param {boolean} human
 * @returns {HTMLElement | null}
 */
function menuMessage(A, m, human) {
  /** @type {MenuItem[]} */
  const items = [];
  if (replyable(A, m)) {
    const who = A.deps.authorName(m.author);
    items.push({ libelle: tp('msg.reply_menu', { nom: who }), titre: tp('msg.reply_tip', { nom: who }),
      agir: () => triggerQuickReply(m) });
  }
  if (canReact(m)) {
    items.push({ libelle: tp('msg.react_dots'), titre: tp('msg.react_tip'),
      agir: () => openPalette(m) });
  }
  const textValue = messageText(m);
  if (textValue) {
    items.push({ libelle: tp('msg.copy_text'), titre: tp('msg.copy_text_tip'),
      agir: async () => copyNotice(await copyText(textValue)) });
  }
  if (human && !m.hidden) {
    items.push({ libelle: tp('msg.hide_thread'), titre: tp('msg.hide_thread_tip', { geste: tp('msg.show_hidden') }), agir: () => hide(A, m, true) });
  }
  if (human && m.hidden) items.push({ libelle: tp('msg.unhide'), titre: tp('msg.unhide_tip'), agir: () => hide(A, m, false) });
  if (m.author && A.participationList.get(m.thread_id) !== false) {
    items.push({ libelle: tp('msg.erase_dots'), danger: true, titre: tp('msg.erase_tip'),
      agir: () => eraseWindow({ genre: 'message', nom: '', chemin: erasePath(m.thread_id, 'message', m.id), rangeable: human && !m.hidden,
        // eraseWindow types the server output as unknown; it is spread into a message, so it is asserted to an object.
        apres: (out) => replaceMessage(A, { ...m, ...(/** @type {object} */ (out)), thread_id: m.thread_id }) }) });
  }
  return items.length ? menuPoints(items, tp('msg.actions_on_message')) : null;
}
