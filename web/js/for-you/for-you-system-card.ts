import { $, ago, api, clear, doSessionName, errorBox, h, humanAgent, navigate, sessionAddress } from '../core/core.ts';
import { svgIcon } from '../core/core-dom.ts';
import { errorStatus } from '../core/core-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { t } from '../i18n/i18n.ts';
import { forYouSpaceBadge, ptState, showForYouToast } from './for-you-shared.ts';
import { getCurrentUser, isPlatformAdmin } from '../shell/state.ts';
import { choiceBlock } from './for-you-system-choices.ts';
import { completeContent, contentNodes, gatewayResult, keepContent } from './for-you-system-parts.ts';
import { reconnectZone } from './for-you-system-reconnect.ts';
import { providerName, toolDisplayName } from '../core/tools.ts';
import { permissionParts, timeLeft } from './for-you-permission.ts';
import { noChoiceHeld, systemViews, viewSignature } from './for-you-system-pure.ts';
import { installFillToast, sendAnswer } from './for-you-structure-request-pure.ts';

export type SystemView = import('./for-you-system-pure.ts').SystemView;
export type Row = import('./for-you-frieze-pure.ts').Row;
export type SystemHooks = {
  onFlight: (inFlight: boolean) => void;
  onSent: () => void;
  onOver: () => void;
  onResize: () => void;
  onKeep: () => void;
  onRefresh: () => void;
};
export type CardParts = {
  end: (() => void)|null;
  body: (Node|null)[];
  answers: HTMLElement|null;
  side: HTMLElement;
  chosen: (() => HTMLElement|null);
  reason?: HTMLInputElement|HTMLTextAreaElement|null;
};

const names = () => ({ session: doSessionName, agent: humanAgent, tool: toolDisplayName, provider: providerName,
  admin: getCurrentUser() !== null && isPlatformAdmin() });

export const views = () => systemViews(ptState.data, names());

export const isSystemCard = (row: Row|null|undefined) => !!row && (row.kind === 'permission' || row.card === true);

const ends: WeakMap<HTMLElement, () => void> = new WeakMap();

function screenLink(view: SystemView) {
  const thread = view.threadId;
  const href = thread != null ? `/threads/${thread}` : view.screen.href;
  return h('a', { class: 'link pt-sys-go', href, title: thread != null ? view.threadSubject || null : null,
    text: thread != null ? tp('sys.open_thread') : view.screen.label,
    onclick: (ev: Event) => { ev.preventDefault(); navigate(href); } });
}

function seenParts(view: SystemView, hooks: SystemHooks): CardParts {
  const stat = h('div', { class: 'pt-qstat' });
  const action = view.seen;
  const button = action ? h('button', { class: 'btn primary', type: 'button', text: action.label || tp('pt.seen') }) : null;
  button?.addEventListener('click', async () => {
    if (!action) return;
    button.disabled = true;
    clear(stat);
    hooks.onFlight(true);
    try {
      await api('POST', action.path, action.body);
    } catch (e) {
      hooks.onFlight(false);
      button.disabled = false;
      if (errorStatus(e) !== 401) stat.appendChild(errorBox(e));
      return;
    }
    hooks.onFlight(false);
    hooks.onSent();
    hooks.onRefresh();
  });
  const link = view.link || ((view.kind === 'handoff' || view.kind === 'launch_refusal') && view.threadId != null ? view.screen : null);
  const more = link ? h('a', { class: button ? 'link' : 'btn primary', href: link.href, text: link.label,
    onclick: (ev: Event) => { ev.preventDefault(); navigate(link.href); } }) : null;
  return { end: null, body: [], answers: null, chosen: () => null,
    side: h('div', { class: 'pt-sys-seen' }, button, more, stat) };
}

const choices: Map<string, {id: string|null, reason: string}> = new Map();
const notes: Map<string, string> = new Map();

function choiceParts(view: SystemView, hooks: SystemHooks): CardParts {
  let held = choices.get(view.key);
  if (!held) { held = noChoiceHeld(); choices.set(view.key, held); }
  const note = h('p', { class: 'pt-structure-note', role: 'status', text: notes.get(view.key) || '' });
  note.hidden = !notes.has(view.key);
  const closing = view.close ? h('button', { class: 'pt-sys-close', type: 'button', text: tp('structures.req_close') }) : null;
  const block = choiceBlock(view.choices, { held, send: async (choice, reason) => {
    hooks.onFlight(true);
    notes.delete(view.key);
    note.hidden = true;
    if (closing) closing.disabled = true;
    const body = choice.reason ? { ...choice.body, [choice.reason.field]: reason || null } : choice.body;
    let answer;
    try {
      if (view.kind !== 'structure') answer = await api('POST', choice.path, body);
      else {
        const outcome = await sendAnswer(async (sent) => {
          answer = await api('POST', choice.path, sent);
          return answer;
        }, body);
        if (outcome !== 'done') showForYouToast(tp(`structures.req_${outcome}`));
        else {
          const toast = installFillToast((view.item as { gesture?: string } | null)?.gesture, choice.id, answer);
          if (toast) showForYouToast(toast);
        }
      }
    } finally {
      hooks.onFlight(false);
      if (closing) closing.disabled = false;
    }
    choices.delete(view.key);
    if (choice.toast) showForYouToast(choice.toast);
    if (choice.result === 'gateway') {
      hooks.onKeep();
      const card = block.side.closest('.pt-fr-sys');
      if (card) gatewayResult((card as HTMLElement), view, answer, hooks.onSent);
      return;
    }
    if (!choice.stays) hooks.onSent();
    hooks.onRefresh();
  } });
  const { close } = view;
  if (close && closing) {
    closing.addEventListener('click', async () => {
      closing.disabled = true;
      hooks.onFlight(true);
      $('.pt-structure-close-error', block.side)?.remove();
      try {
        await api('POST', close.path);
        hooks.onSent();
      } catch (e) {
        closing.disabled = false;
        if (errorStatus(e) !== 401) block.side.appendChild(h('div', { class: 'pt-structure-close-error' }, errorBox(e)));
      } finally {
        hooks.onFlight(false);
      }
      hooks.onRefresh();
    });
    block.side.prepend(h('div', { class: 'pt-qhead' }, closing));
  }
  if (view.kind === 'structure') block.side.appendChild(note);
  return { end: null, body: [], answers: block.answers, side: block.side, chosen: block.chosen };
}

function structureBadge() {
  const label = tp('structures.req_badge');
  return h('span', { class: 'pt-structure-badge', title: label, role: 'img', 'aria-label': label },
    svgIcon(['M9 3h6v5H9z', 'M3 16h6v5H3z', 'M15 16h6v5h-6z', 'M12 8v4', 'M6 16v-4h12v4'], { viewBox: '0 0 24 24', strokeWidth: 2 }),
    h('span', { class: 'pt-structure-badge-text', text: label }));
}

function detailsNode(view: SystemView) {
  if (!view.details.length) return null;
  return h('details', { class: 'pt-sys-details' }, h('summary', { text: tp('sys.details') }),
    h('dl', null, view.details.flatMap((d) => [h('dt', { text: d.label }), h('dd', { text: d.text })])));
}

function systemCard(view: SystemView, hooks: SystemHooks) {
  const permission = view.permission ?? null;
  const parts = permission && !view.seen ? permissionParts(permission, hooks)
    : view.kind === 'disconnection' ? { ...seenParts(view, hooks), side: reconnectZone(view.item, () => { hooks.onSent(); hooks.onRefresh(); }) }
      : view.choices.length ? choiceParts(view, hooks) : seenParts(view, hooks);
  const content = contentNodes(view);
  const card = h('article', { class: 'pt-card pt-fr-sys' + (permission ? ' pt-fr-perm' : '')
    + (view.kind === 'structure' ? ' pt-fr-structure' : ''),
    'aria-label': view.title },
  h('div', { class: 'pt-cwho', title: permission ? sessionAddress(permission) : view.who },
    h('span', { class: 'pt-cfil', text: view.who }),
    view.project && view.project !== view.who ? h('b', { class: 'pt-cname', text: view.project }) : null,
    view.kind === 'structure' ? structureBadge() : null,
    view.at ? h('span', { class: 'pt-cage', dataset: { at: view.at }, text: ago(view.at) }) : null,
    view.until ? h('span', { class: 'pt-cage pt-cuntil', text: view.until }) : null,
    forYouSpaceBadge(view.item),
    screenLink(view)),
  h('h2', { class: 'pt-ctitle', text: view.title }),
  h('div', { class: 'pt-cbody pt-qtext deplie' }, content, parts.body,
    detailsNode(view)),
  parts.answers,
  parts.side);
  if (view.aid != null) card.dataset.aid = String(view.aid);
  if (parts.end) ends.set(card, parts.end);
  card.dataset.key = view.key;
  card.dataset.sig = viewSignature(view);
  if (view.partial) card.dataset.partial = '1';
  keepContent(card, content);
  card.addEventListener('keydown', (ev: KeyboardEvent) => {
    const chosen = parts.chosen();
    if (ev.key !== 'Escape' || !chosen) return;
    ev.preventDefault();
    ev.stopPropagation();
    chosen.click();
  });
  card.querySelector('.pt-sys-details')?.addEventListener('toggle', () => hooks.onResize());
  return card;
}

function markOver(card: HTMLElement, view: SystemView) {
  if ($('.pt-perm-over', card)) return;
  ends.get(card)?.();
  for (const el of (card.querySelectorAll('.pt-copt, .pt-free input, .pt-free textarea, .pt-free button, .pt-sys-close, .pt-sys-seen button') as NodeListOf<HTMLButtonElement|HTMLInputElement|HTMLTextAreaElement>)) {
    el.disabled = true;
  }
  const side = $('.pt-free', card) || $('.pt-sys-seen', card) || card;
  side.appendChild(h('p', { class: 'pt-perm-over', role: 'status',
    text: tp(view.kind === 'permission' ? 'perm.over' : 'sys.over') }));
}

export function wholeTitle(usual: string, decisions: number) {
  if (!ptState.data) return usual;
  const n = decisions + views().filter((v) => v.asks && !ptState.sysSettled.has(v.key)).length;
  if (!n) return usual;
  return n === 1 ? t('pt.one_decision') : t('pt.n_decisions', { n });
}

function paintTitle(h1: HTMLElement) {
  const { usual, waiting } = h1.dataset;
  if (!usual) return;
  const title = ptState.openInfo ? tp('sys.info_title') : wholeTitle(usual, Number(waiting) || 0);
  if (h1.textContent !== title) h1.textContent = title;
}

export function writeTitle(h1: HTMLElement, usual: string, decisions: number) {
  h1.dataset.usual = usual;
  h1.dataset.waiting = String(decisions);
  paintTitle(h1);
}

export function followTitle(open: Row|undefined) {
  ptState.openInfo = !!open?.card && !views().find((v) => v.key === open.key)?.asks;
  const h1 = $('#view-pourtoi .pt-hero .pt-h1');
  if (h1) paintTitle(h1);
}

const OVER_MS = 3000;

export type PaneHooks = {
  open: () => Row | undefined;
  nextFrom: (key: string) => string | null;
  leave: (key: string, wait?: number) => void;
  update: () => void;
  show: () => void;
  resized: () => void;
};

export function systemPane(list: PaneHooks) {
  let over: Row | null = null;
  let shown: SystemView | null = null;
  let held: Row | null = null;

  function overThenNext(row: Row) {
    over = row;
    setTimeout(() => {
      if (over !== row) return;
      over = null;
      const key = list.nextFrom(row.key);
      ptState.sysSettled.add(row.key);
      if (key) list.leave(key);
      else list.update();
    }, OVER_MS);
  }

  function sent(key: string) {
    if (held?.key === key) held = null;
    ptState.sysSettled.add(key);
    const next = list.nextFrom(key);
    if (next) list.leave(next, 450);
    else list.update();
  }

  function resized(main: HTMLElement) {
    const card = $('.pt-fr-sys', main);
    if (card) { delete card.dataset.holds; delete card.dataset.frozen; }
    list.resized();
  }

  function complete(card: HTMLElement, view: SystemView, main: HTMLElement) {
    completeContent(card, view, () => resized(main));
    delete card.dataset.partial;
    card.dataset.sig = viewSignature(view);
  }

  const build = (view: SystemView, main: HTMLElement) => systemCard(view, {
    onFlight: (on) => { if (on) ptState.sends.add(view.key); else ptState.sends.delete(view.key); },
    onSent: () => sent(view.key),
    onOver: () => {
      const row = list.open();
      if (row && row.key === view.key) { overThenNext(row); list.show(); }
    },
    onKeep: () => { const row = list.open(); if (row?.key === view.key) held = row; },
    onRefresh: () => { ptState.callbacks.refreshForYou?.('geste'); },
    onResize: () => resized(main),
  });

  return {
    reset() { over = null; shown = null; held = null; choices.clear(); },
    kept: (selected: string | null) => [over, held].find((r) => r && r.key === selected) || null,
    watch(row: Row | undefined, read: () => Row[]) {
      if (row && isSystemCard(row) && over?.key !== row.key && held?.key !== row.key && !ptState.sysSettled.has(row.key)
        && !read().some((r) => r.key === row.key)) overThenNext(row);
    },
    show(main: HTMLElement, zone: HTMLElement, row: Row | undefined): boolean {
      const wanted = row && isSystemCard(row) ? row.key : null;
      if (wanted) shown = views().find((v) => v.key === wanted) || shown;
      const view = wanted && shown?.key === wanted ? shown : null;
      let card = $('.pt-fr-sys', main);
      if (held && held.key !== wanted) held = null;
      if (card && view && card.dataset.key === wanted && card.dataset.partial && !view.partial) complete(card, view, main);
      if (card && (!view || card.dataset.key !== wanted || (held?.key !== wanted && card.dataset.sig !== viewSignature(view)))) { card.remove(); card = null; }
      if (!view || !wanted) return false;
      if (!card) {
        card = build(view, main);
        zone.before(card);
      }
      const age = $('.pt-cage', card);
      if (age && view.at) age.textContent = ago(view.at);
      if (view.permission) timeLeft(card, view.permission);
      if (over?.key === wanted) markOver(card, view);
      return true;
    },
  };
}
