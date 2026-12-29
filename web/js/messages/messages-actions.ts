
import { $$, api, clear, copyNotice, copyText, errorBox, h, when } from '../core/core.ts';
import { errorStatus, errorWhy } from '../core/core-pure.ts';
import { openDialog } from '../core/dialog.ts';
import { bindMenu, fillMenuItems } from '../core/menu.ts';
import { noCarrierText } from '../attachments/attachments-pure.ts';
import { CAUSE_MAX, eraseBody, erasePath, eraseRefusal, eraseText, erasureCause, hiddenLabel,
  hidePath, hiderName } from '../documents/documents-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { textToCopy } from '../composer/markdown-pure.ts';
import { canQuickReply } from '../composer/quote-pure.ts';
import { openPalette } from './reactions.ts';
import { canReact } from './reactions-pure.ts';

export type Msg = import('../events/events-shared-pure.ts').ThreadLine & {
  _local?: boolean, _localState?: string, viewed_doc?: number, removal_reason?: string
};

export type MenuItem = { libelle: string, titre?: string, agir: () => unknown, danger?: boolean };

export type ActionsDeps = {
  getMsgsById: () => Map<number, Msg>,
  authorName: (author: unknown) => string,
  msgHead: (m: Msg) => HTMLElement,
  replyLine: (m: Msg, byId: Map<number, Msg>) => HTMLElement,
  refNodes: (text: string) => unknown,
  renderMessageEl: (m: Msg, byId: Map<number, Msg>, group?: Msg[] | null, withdrawal?: { depliee?: boolean, qui?: string | null, raison?: string | null } | null) => HTMLElement,
  renderElementsOf: (list: Msg[], byId: Map<number, Msg>) => Node[],
  renderLazyBlocks: (el: Element) => void
};

export type ActionsState = {
  deps: ActionsDeps, seenHidden: Set<number>, hereHidden: Set<number>,
  participationList: Map<number, boolean>, openThreads: Map<number, boolean>
};

const HIDDEN_Q = 'odea.questionsRetireesMasquees';

export type Apiv3MessageHiddenResponse = import('../../../tests/front/types/api.generated.js').Apiv3MessageHiddenResponse;

function hiddenQuestions(): number[] {
  try { return JSON.parse(localStorage.getItem(HIDDEN_Q) || '[]') || []; }
  catch (e) { return []; }
}

function setQuestionHidden(id: number, yes: boolean) {
  const l = hiddenQuestions().filter((x) => x !== id);
  try {
    if (yes) l.push(id);
    localStorage.setItem(HIDDEN_Q, JSON.stringify(l));
  } catch (e) {}
}

export function messageText(m: Msg): string {
  return textToCopy(m, m.attachment ? noCarrierText(m.content) : m.content);
}

export function menuPoints(items: MenuItem[], tagLabel: string): HTMLElement {
  const pop = h('div', { class: 'menu-pop msg-menu-pop', role: 'menu', hidden: true });
  const b = h('button', { class: 'msg-menu-b', type: 'button', text: '⋯', title: tagLabel,
    'aria-label': tagLabel, 'aria-haspopup': 'menu', 'aria-expanded': 'false' });
  const clean = items.filter((x) => !x.danger);
  const reds = items.filter((x) => x.danger);
  const mapped: Array<{ label: string, title: string | null, danger?: boolean, onSelect: () => unknown } | '-'> = clean.map((x) => ({ label: x.libelle, title: x.titre || null, onSelect: x.agir }));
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

export function eraseWindow({ genre: kind, nom: name, chemin: filePath, apres: after, rangeable: fileable }: { genre: string, nom: string, chemin: string, apres: (out: unknown) => void, rangeable: boolean }) {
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
  const say = (t?: string | null) => { err.textContent = t || ''; err.hidden = !t; };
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
  win.addEventListener('submit', async (ev: Event) => {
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
      if (errorStatus(e) === 401) return;
      say(eraseRefusal(e) || errorWhy(e) || 'Erreur.');
    }
  });
}

export function createMessageActions(deps: ActionsDeps) {
  const A: ActionsState = {
    deps,
    seenHidden: new Set(),
    hereHidden: new Set(),
    participationList: new Map(),
    openThreads: new Map(),
  };
  return {
    viewHidden: (tid: number) => viewHidden(A, tid),
    hiddenParam: (tid: number) => hiddenParam(A, tid),
    recordParticipation: (tid: number, yes: unknown, open: boolean = false) =>
      recordParticipation(A, tid, yes, open),
    replyable: (m: Msg) => replyable(A, m),
    triggerQuickReply: (m: Msg) => triggerQuickReply(m),
    quickReplyButton: (m: Msg) => quickReplyButton(A, m),
    locallyHiddenQuestion: (m: Msg) => hiddenQuestions().includes(m.id),
    retreatCardEl: (m: Msg, byId: Map<number, Msg>, withdrawal: { qui?: string | null, raison?: string | null } | null | undefined,
      { cls, style, av }: { cls: string, style?: string, av: unknown }) =>
      retreatCardEl(A, m, byId, withdrawal, { cls, style, av }),
    hiddenQuestionLine: (m: Msg) => hiddenQuestionLine(A, m),
    deleteControl: (m: Msg) => deleteControl(A, m),
    hiddenLine: (m: Msg) => hiddenLine(A, m),
    hiddenHead: (m: Msg) => hiddenHead(A, m),
    menuMessage: (m: Msg, human: boolean) => menuMessage(A, m, human),
    messageText,
  };
}

function viewHidden(A: ActionsState, tid: number): boolean { return A.seenHidden.has(tid); }

function hiddenParam(A: ActionsState, tid: number): string { return A.seenHidden.has(tid) ? '&hidden=true' : ''; }

function toggleHidden(A: ActionsState, tid: number) {
  if (A.seenHidden.has(tid)) A.seenHidden.delete(tid); else A.seenHidden.add(tid);
  window.dispatchEvent(new CustomEvent('odea:masques', { detail: { tid } }));
}

function recordParticipation(A: ActionsState, tid: number, yes: unknown, open: boolean = false) {
  A.participationList.set(tid, !!yes);
  A.openThreads.set(tid, !!open);
}

function replyable(A: ActionsState, m: Msg): boolean {
  return canQuickReply(m, {
    participating: A.participationList.get(m && m.thread_id) === true,
    open: A.openThreads.get(m && m.thread_id) === true,
  });
}

function triggerQuickReply(m: Msg) {
  window.dispatchEvent(new CustomEvent('odea:repondre-message', { detail: { tid: m.thread_id, message: m } }));
}

function quickReplyButton(A: ActionsState, m: Msg): HTMLElement {
  const who = A.deps.authorName(m.author);
  const tip = tp('msg.reply_tip', { nom: who });
  const b = h('button', {
    class: 'msg-reply-b',
    type: 'button',
    text: '↩',
    title: tip,
    'aria-label': tip,
  });
  b.addEventListener('click', (ev: Event) => {
    ev.stopPropagation();
    triggerQuickReply(m);
  });
  return b;
}

function hiddenQuestionLine(A: ActionsState, m: Msg): HTMLElement {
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

function withdrawalZoneEl(A: ActionsState, m: Msg, withdrawal: { qui?: string | null, raison?: string | null } | null | undefined): HTMLElement {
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

function retreatCardEl(A: ActionsState, m: Msg, byId: Map<number, Msg>, withdrawal: { qui?: string | null, raison?: string | null } | null | undefined, { cls, style, av }: { cls: string, style?: string, av: unknown }): HTMLElement {
  return h('div', { class: `${cls} retiree`, style, dataset: { mid: m.id } }, av, A.deps.msgHead(m),
    m.reply_to ? A.deps.replyLine(m, byId) : null,
    m.summary ? h('div', { class: 'msg-summary' }, h('strong', { text: tp('msg.summary_colon') }), A.deps.refNodes(m.summary)) : null,
    withdrawalZoneEl(A, m, withdrawal));
}

function deleteControl(A: ActionsState, m: Msg): { bouton: HTMLElement, panneau: HTMLElement } {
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
      // DELETE shares the hide route and returns a partial hidden-response, not a full message; left untyped.
      const out = await api('DELETE', `/api/v3/threads/${m.thread_id}/messages/${m.id}${q}`);
      const msgsById = A.deps.getMsgsById();
      msgsById.set(out.id, out);
      const old = document.querySelector(`.msg[data-mid="${out.id}"]`);
      if (old) old.replaceWith(A.deps.renderMessageEl(out, msgsById));
    } catch (e) {
      btnOk.disabled = false;
      if (errorStatus(e) !== 401) clear(status).appendChild(errorBox(e));
    }
  });
  const button = h('button', { class: 'msg-del-btn', type: 'button', text: tp('msg.delete_lower'),
    title: tp('msg.delete_this_tip'), onclick: () => { panel.hidden = false; } });
  return { bouton: button, panneau: panel };
}

function replaceMessage(A: ActionsState, m: Msg) {
  const msgsById = A.deps.getMsgsById();
  msgsById.set(m.id, m);
  for (const old of document.querySelectorAll(`[data-mid="${m.id}"]`)) {
    if (!old.isConnected || !old.closest('.messages')) continue;
    const line = (old.closest('[data-groupe]') as HTMLElement | null);
    if (line) {
      const next = (line.dataset.groupe as string).split(',').map((id) => msgsById.get(Number(id))).filter(Boolean);
      line.replaceWith(...A.deps.renderElementsOf((next as Msg[]), msgsById));
    } else old.replaceWith(A.deps.renderMessageEl(m, msgsById));
  }
}

function sayRefusal(m: Msg, e: unknown) {
  const el = document.querySelector(`.messages [data-mid="${m.id}"]`);
  if (!el || errorStatus(e) === 401) return;
  const old = el.querySelector(':scope > .msg-action-err');
  if (old) old.remove();
  el.appendChild(h('div', { class: 'msg-action-err' }, errorBox(e)));
}

async function hide(A: ActionsState, m: Msg, yes: boolean) {
  try {
    const out: Apiv3MessageHiddenResponse = await api('POST', hidePath(m.thread_id, m.id, yes));
    if (yes) A.hereHidden.add(m.id); else A.hereHidden.delete(m.id);
    replaceMessage(A, { ...m, ...out, thread_id: m.thread_id });
  } catch (e) {
    sayRefusal(m, e);
  }
}

function hider(A: ActionsState, m: Msg): string {
  // m.author can be a handle record or a plain string.
  const author = (m.author as { handle?: string } | string | null | undefined);
  const authorHandle = author && typeof author === 'object'
    ? author.handle
    : (typeof author === 'string' ? author : '');
  return hiderName(m.hidden_by, authorHandle, m.author ? A.deps.authorName(m.author) : '');
}

function hiddenLine(A: ActionsState, m: Msg): HTMLElement {
  const cancel = A.hereHidden.has(m.id)
    ? h('button', { class: 'msg-masque-b', type: 'button', text: tp('common.cancel'), title: tp('msg.restore_tip'),
      onclick: () => hide(A, m, false) }) : null;
  return h('div', { class: 'msg-masque', role: 'note', dataset: { mid: m.id } },
    h('span', { class: 'msg-masque-x', text: hiddenLabel(hider(A, m), m.hidden_at ? when(m.hidden_at) : '') }),
    cancel,
    h('button', { class: 'msg-masque-b msg-masque-view', type: 'button', text: tp('msg.show_hidden'),
      title: tp('msg.show_hidden_tip'), onclick: () => toggleHidden(A, m.thread_id) }));
}

function hiddenHead(A: ActionsState, m: Msg): HTMLElement {
  return h('div', { class: 'msg-masque-head' },
    h('span', { text: hiddenLabel(hider(A, m), m.hidden_at ? when(m.hidden_at) : '') }),
    h('button', { class: 'msg-masque-b msg-masque-view', type: 'button', text: tp('msg.hide_hidden'),
      onclick: () => toggleHidden(A, m.thread_id) }));
}

function menuMessage(A: ActionsState, m: Msg, human: boolean): HTMLElement | null {
  const items: MenuItem[] = [];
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
        apres: (out) => replaceMessage(A, { ...m, ...((out as object)), thread_id: m.thread_id }) }) });
  }
  return items.length ? menuPoints(items, tp('msg.actions_on_message')) : null;
}
