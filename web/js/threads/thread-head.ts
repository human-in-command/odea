
import { h, signal } from '../core/core.ts';
import { accessLabel } from './access-pure.ts';
import { loadDocuments } from '../documents/documents.ts';
import { goalCardSig } from './goal-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { isHidden, visibilityLine, whoLabel } from './one-to-one-thread-pure.ts';
import { peopleCard } from '../participants/participants.ts';
import { panelGateway } from './thread-gateway.ts';
import { actionsMenu, backButton, closePanel, closingBanner, goalPanel, joinChip,
  openToTeamPanel, panelAccess, renamePanel, reopenPanel, windowPanel } from './thread-panels.ts';
import { ic, isTracking, iTakePart, scopePill, threadEssence, threadTagsHead, toggleTracking } from './thread-prefs.ts';
import { threadDelegationsZone } from './thread-delegations.ts';
import { threadStepsZone } from './thread-steps.ts';
import { cardWakeups, closeRail, decisionsBlock, goalCard, guestsBadge, onPhone, openRail, railIdent,
  showAtRail, threadFacts, wakeupBannerOf, wakeupPillOf } from './thread-rail.ts';

export type ThreadDetail = import('./thread-prefs.ts').ThreadDetail;
export type RailElement = import('./thread-prefs.ts').RailElement;

export function emptyRail(): {rail: RailElement, veil: HTMLElement} {
  const rail = (h('aside', { class: 'thread-rail', 'aria-label': tp('fil.rail_aria') }) as RailElement);
  const veil = h('div', { class: 'rail-veil', hidden: true, onclick: () => closeRail(rail, true) });
  rail.__veil = veil;
  return { rail, veil };
}

function followChip(id: number) {
  const b = h('button', { class: 'chip' + (isTracking(id) ? ' on' : ''), type: 'button',
    text: isTracking(id) ? tp('fil.following') : tp('fil.follow'),
    title: tp('fil.follow_tip') });
  b.addEventListener('click', () => {
    toggleTracking(id);
    b.classList.toggle('on', isTracking(id));
    b.textContent = isTracking(id) ? tp('fil.following') : tp('fil.follow');
    signal({ pourtoi: true });
  });
  return b;
}

export function headActions(t: ThreadDetail, id: number, col: HTMLElement, rail: RailElement): { closing: ReturnType<typeof closePanel> | null, reopening: ReturnType<typeof reopenPanel> | null,
  renaming: ReturnType<typeof renamePanel> | null, access: ReturnType<typeof panelAccess> | null,
  gateway: ReturnType<typeof panelGateway> | null, goalEdit: ReturnType<typeof goalPanel> | null,
  join: ReturnType<typeof joinChip>, openTeam: ReturnType<typeof openToTeamPanel> | null,
  follow: ReturnType<typeof followChip> | null, menu: ReturnType<typeof actionsMenu> } {
  const closing = t.state === 'open' ? closePanel(t) : null;
  const reopening = t.state === 'closed' ? reopenPanel(t) : null;
  const renaming = t.state !== 'archived' ? renamePanel(t) : null;
  const access = accessLabel(t) ? panelAccess(t) : null;
  const gateway = t.state === 'open' && iTakePart(t) ? panelGateway(t) : null;
  const goalEdit = t.state !== 'archived' ? goalPanel(t) : null;
  const join = joinChip(t, col);
  const openTeam = isHidden(t) && t.state !== 'archived' ? openToTeamPanel(t) : null;
  const follow = !iTakePart(t) ? followChip(id) : null;
  rail.__jumpWho = h('button', { class: 'rail-jump th-who', type: 'button',
    title: tp('fil.participants_tip'),
    onclick: () => showAtRail(rail, '.thread-people') },
  ic('qui'), h('span', { class: 'th-qui-n', text: whoLabel((t.participants || []).length) }));
  rail.__jumpDocs = h('button', { class: 'rail-jump th-docs', type: 'button', hidden: true,
    title: tp('fil.docs_tip'),
    onclick: () => showAtRail(rail, '.thread-docs') });
  const menu = actionsMenu(id, rail, [windowPanel(t), renaming, access, gateway, closing, reopening]);
  return { closing, reopening, renaming, access, gateway, goalEdit, join, openTeam, follow, menu };
}

function teamSlot(t: ThreadDetail) {
  const pill = scopePill(t);
  return pill ? h('span', { class: 'th-team-slot' }, pill) : null;
}

export function fillHead(col: HTMLElement, t: ThreadDetail, rail: RailElement, actions: ReturnType<typeof headActions>): HTMLElement {
  const { closing, reopening, renaming, access, gateway, goalEdit, join, openTeam, follow, menu } = actions;
  const delegations = threadDelegationsZone();
  const steps = threadStepsZone(t);
  col.appendChild(h('div', { class: 'thread-head' },
    h('div', { class: 'th-line' },
      backButton(),
      h('h1', { class: 'thread-title', text: t.subject,
        onclick: () => { if (onPhone()) { openRail(rail); rail.scrollTop = 0; } } }),
      teamSlot(t),
      wakeupPillOf(t, rail),
      join || follow ? h('span', { class: 'th-actions' }, join, follow) : null,
      menu.el),
    h('div', { class: 'th-under' },
      rail.__jumpWho,
      guestsBadge(t, gateway),
      threadTagsHead(t, { skipScope: true }),
      h('span', { class: 'thread-essence', text: threadEssence(t) }),
      rail.__jumpDocs),
    delegations,
    steps,
    isHidden(t) ? h('p', { class: 'thread-vis' },
      h('span', { text: visibilityLine(t) }),
      openTeam ? ' · ' : null, openTeam ? openTeam.button : null) : null));
  const wakeupBanner = wakeupBannerOf(t, rail);
  if (wakeupBanner) col.appendChild(wakeupBanner);
  for (const action of [openTeam, renaming, access, gateway, goalEdit, closing, reopening]) {
    if (action) col.appendChild(action.panel);
  }
  const banner = closingBanner(t);
  if (banner) col.appendChild(banner);
  return delegations;
}

export function fillRail(rail: RailElement, t: ThreadDetail, { openTeam, goalEdit, menu }: ReturnType<typeof headActions>) {
  rail.appendChild(h('div', { class: 'rail-head' },
    h('span', { class: 'rail-handle', 'aria-hidden': 'true' }),
    h('span', { class: 'rail-title', text: tp('fil.the_thread') }),
    h('button', { class: 'rail-close', type: 'button', 'aria-label': tp('fil.close_panel'), title: tp('fil.close_panel'),
      onclick: () => closeRail(rail, true) }, ic('croix'))));
  rail.appendChild(railIdent(t, rail, openTeam));
  const goal = goalCard(t, goalEdit ? goalEdit.button : null);
  if (goal) { goal.dataset.sig = goalCardSig(t); rail.appendChild(goal); }
  rail.appendChild(peopleCard(t));
  const decReg = decisionsBlock(t);
  rail.appendChild(h('div', { class: 'card thread-tracking' },
    cardWakeups(t), decReg, threadFacts(t)));
  rail.appendChild(menu.actions);
  loadDocuments(rail, t);
}
