import { api, clear, doSessionName, errorBox, h, humanAgent } from '../core/core.ts';
import { errorStatus } from '../core/core-pure.ts';
import { agreementView } from '../for-you/for-you-agreement-pure.ts';
import { SYSTEM_REASON_MAX } from '../for-you/for-you-system-kinds-pure.ts';
import { ptState } from '../for-you/for-you-shared.ts';
import { currentAppLanguage, tp } from '../i18n/i18n-pure.ts';
import { agreementThreadSignature, pendingThreadAgreements, type Agreement } from './thread-agreements-pure.ts';

type Draft = { refuseOpen: boolean; reason: string; inFlight: boolean };

const drafts = new Map<number, Draft>();

function draftOf(id: number): Draft {
  let d = drafts.get(id);
  if (!d) {
    d = { refuseOpen: false, reason: '', inFlight: false };
    drafts.set(id, d);
  }
  return d;
}

function agreementControls(cardId: number, draft: Draft, yesLabel: string, yesDetail: string|undefined,
  noLabel: string, noDetail: string|undefined, placeholder: string, stat: HTMLElement) {
  const acceptBtn = h('button', { class: 'btn primary', type: 'button', text: yesLabel,
    title: yesDetail || null }) as HTMLButtonElement;
  const refuseBtn = h('button', { class: 'btn danger', type: 'button', text: noLabel,
    title: noDetail || null }) as HTMLButtonElement;
  const reasonInput = h('input', {
    class: 'pt-permission-reason thread-agreement-reason',
    type: 'text', maxlength: String(SYSTEM_REASON_MAX), placeholder, 'aria-label': placeholder, value: draft.reason,
  }) as HTMLInputElement;
  reasonInput.value = draft.reason;
  const sendBtn = h('button', { class: 'btn danger', type: 'button', text: tp('pt.send') }) as HTMLButtonElement;
  const cancelBtn = h('button', { class: 'btn', type: 'button', text: tp('common.cancel') }) as HTMLButtonElement;
  const actionsRow = h('div', { class: 'pt-compact-actions' }, acceptBtn, refuseBtn);
  const refuseRow = h('div', { class: 'thread-agreement-refuse' }, reasonInput, sendBtn, cancelBtn);

  const sync = () => {
    acceptBtn.disabled = draft.inFlight;
    refuseBtn.disabled = draft.inFlight;
    actionsRow.hidden = draft.refuseOpen;
    refuseRow.hidden = !draft.refuseOpen;
    reasonInput.disabled = draft.inFlight;
    sendBtn.disabled = draft.inFlight || !draft.reason.trim();
    cancelBtn.disabled = draft.inFlight;
  };

  const submit = async (body: { answer: 'yes' } | { answer: 'no'; reason: string }) => {
    draft.inFlight = true;
    sync();
    clear(stat);
    try {
      await api('POST', `/api/v3/agreements/${cardId}/answer`, body);
      drafts.delete(cardId);
      await ptState.callbacks.refreshForYou?.('geste');
    } catch (e) {
      draft.inFlight = false;
      sync();
      if (errorStatus(e) !== 401) stat.appendChild(errorBox(e));
    }
  };

  const cancelRefuse = () => {
    draft.refuseOpen = false;
    draft.reason = '';
    reasonInput.value = '';
    clear(stat);
    sync();
  };

  acceptBtn.addEventListener('click', () => { void submit({ answer: 'yes' }); });
  refuseBtn.addEventListener('click', () => {
    draft.refuseOpen = true;
    sync();
    reasonInput.focus();
  });
  cancelBtn.addEventListener('click', cancelRefuse);
  reasonInput.addEventListener('input', () => { draft.reason = reasonInput.value; sync(); });
  reasonInput.addEventListener('keydown', (ev: KeyboardEvent) => {
    if (ev.key === 'Escape') {
      ev.preventDefault();
      cancelRefuse();
      return;
    }
    if (ev.key === 'Enter' && !draft.inFlight && draft.reason.trim()) {
      ev.preventDefault();
      void submit({ answer: 'no', reason: draft.reason.trim() });
    }
  });
  sendBtn.addEventListener('click', () => {
    const reason = draft.reason.trim();
    if (reason) void submit({ answer: 'no', reason });
  });

  sync();
  return { actionsRow, refuseRow };
}

function agreementCard(card: Agreement, sig: string): HTMLElement {
  const view = agreementView(card, { session: doSessionName, agent: humanAgent });
  const yesChoice = view.choices.find((c) => c.id === 'yes');
  const noChoice = view.choices.find((c) => c.id === 'no');
  const stat = h('div', { class: 'pt-qstat' });
  const { actionsRow, refuseRow } = agreementControls(
    card.id,
    draftOf(card.id),
    yesChoice ? yesChoice.label : tp('ag.accept'),
    yesChoice?.detail,
    noChoice ? noChoice.label : tp('ke.refuse'),
    noChoice?.detail,
    noChoice?.reason?.placeholder || tp('ag.refuse_ph'),
    stat,
  );
  return h('div', {
    class: 'card pt-compact thread-agreement',
    dataset: { aid: String(card.id), sig },
    role: 'status',
  },
  h('div', { class: 'thread-agreement-head' },
    h('span', { class: 'thread-agreement-title', text: view.title }),
    view.details.length ? h('div', { class: 'thread-agreement-meta' },
      ...view.details.map((d) => h('span', { class: 'pt-permission-meta-chip', text: `${d.label}: ${d.text}` }))) : null),
  ...view.lines.map((line) => h('p', { class: 'pt-compact-line', text: line })),
  actionsRow,
  refuseRow,
  stat);
}

export function threadAgreementsZone(): HTMLElement {
  return h('div', { class: 'thread-agreements', hidden: true, 'aria-live': 'polite' });
}

export function setAgreementsThread(zone: HTMLElement | null | undefined, threadId: number): void {
  if (!zone) return;
  const items = pendingThreadAgreements(ptState.data?.agreements, threadId);
  const keepIds = new Set(items.map((a) => a.id));
  for (const id of [...drafts.keys()]) {
    if (!keepIds.has(id)) drafts.delete(id);
  }
  if (!items.length) {
    clear(zone);
    zone.hidden = true;
    return;
  }
  zone.hidden = false;
  const lang = currentAppLanguage();
  const existing = new Map(Array.from(zone.children, (el) => [(el as HTMLElement).dataset.aid || '', el as HTMLElement]));
  for (const [aid, el] of existing) {
    if (!keepIds.has(Number(aid))) el.remove();
  }
  let prev: HTMLElement | null = null;
  for (const card of items) {
    const aid = String(card.id);
    const sig = agreementThreadSignature(card, lang);
    const currentEl = existing.get(aid);
    let el = currentEl;
    if (!el || el.dataset.sig !== sig) {
      const oldInput = currentEl?.querySelector('.thread-agreement-reason') as HTMLInputElement | null;
      const hadFocus = Boolean(oldInput && document.activeElement === oldInput);
      const selStart = hadFocus ? oldInput?.selectionStart : null;
      const selEnd = hadFocus ? oldInput?.selectionEnd : null;
      el = agreementCard(card, sig);
      if (currentEl) currentEl.replaceWith(el);
      if (hadFocus) {
        const newInput = el.querySelector('.thread-agreement-reason') as HTMLInputElement | null;
        if (newInput) {
          newInput.focus();
          if (selStart != null && selEnd != null) newInput.setSelectionRange(selStart, selEnd);
        }
      }
    }
    if (prev ? prev.nextSibling !== el : zone.firstChild !== el) {
      if (typeof zone.insertBefore === 'function') {
        zone.insertBefore(el, prev ? prev.nextSibling : zone.firstChild);
      } else {
        zone.appendChild(el);
      }
    }
    prev = el;
  }
}
