/*
 * Odea v2 — thread-head.js:
 * The top of an open thread sheet and its right column: the header actions and their panels,
 * the title lines, and the cards of the rail.
 *
 * Native ES module, no build tool; imported by thread.js.
 */

import { h, signal } from '../core/core.js';
import { accessLabel } from './access-pure.js';
import { loadDocuments } from '../documents/documents.js';
import { goalCardSig } from './goal-pure.js';
import { tp } from '../i18n/i18n-pure.js';
import { isHidden, visibilityLine, whoLabel } from './one-to-one-thread-pure.js';
import { peopleCard } from '../participants/participants.js';
import { panelGateway } from './thread-gateway.js';
import { actionsMenu, backButton, closePanel, closingBanner, goalPanel, joinChip,
  openToTeamPanel, panelAccess, renamePanel, reopenPanel, windowPanel } from './thread-panels.js';
import { ic, isTracking, iTakePart, scopePill, threadEssence, threadTagsHead, toggleTracking } from './thread-prefs.js';
import { cardWakeups, closeRail, decisionsBlock, goalCard, guestsBadge, onPhone, openRail, railIdent,
  showAtRail, threadFacts, wakeupBannerOf, wakeupPillOf } from './thread-rail.js';

/** @typedef {import('./thread-prefs.js').ThreadDetail} ThreadDetail */
/** @typedef {import('./thread-prefs.js').RailElement} RailElement */

/**
 * The empty rail of a sheet and the veil that closes it on narrow screens.
 * @returns {{rail: RailElement, veil: HTMLElement}}
 */
export function emptyRail() {
  const rail = /** @type {RailElement} */ (h('aside', { class: 'thread-rail', 'aria-label': tp('fil.rail_aria') }));
  const veil = h('div', { class: 'rail-veil', hidden: true, onclick: () => closeRail(rail, true) });
  rail.__veil = veil;
  return { rail, veil };
}

/**
 * The "follow" chip of a thread the human does not take part in.
 * @param {number} id
 */
function followChip(id) {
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

/**
 * The header actions this thread offers, each with its panel, and the menu that lists them.
 * @param {ThreadDetail} t
 * @param {number} id
 * @param {HTMLElement} col
 * @param {RailElement} rail
 * @returns {{ closing: ReturnType<typeof closePanel> | null, reopening: ReturnType<typeof reopenPanel> | null,
 *   renaming: ReturnType<typeof renamePanel> | null, access: ReturnType<typeof panelAccess> | null,
 *   gateway: ReturnType<typeof panelGateway> | null, goalEdit: ReturnType<typeof goalPanel> | null,
 *   join: ReturnType<typeof joinChip>, openTeam: ReturnType<typeof openToTeamPanel> | null,
 *   follow: ReturnType<typeof followChip> | null, menu: ReturnType<typeof actionsMenu> }}
 */
export function headActions(t, id, col, rail) {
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

/**
 * The title lines, then the banners and the panels under them.
 * @param {HTMLElement} col
 * @param {ThreadDetail} t
 * @param {RailElement} rail
 * @param {ReturnType<typeof headActions>} actions
 */
export function fillHead(col, t, rail, actions) {
  const { closing, reopening, renaming, access, gateway, goalEdit, join, openTeam, follow, menu } = actions;
  col.appendChild(h('div', { class: 'thread-head' },
    h('div', { class: 'th-line' },
      backButton(),
      h('h1', { class: 'thread-title', text: t.subject,
        onclick: () => { if (onPhone()) { openRail(rail); rail.scrollTop = 0; } } }),
      scopePill(t),
      wakeupPillOf(t, rail),
      join || follow ? h('span', { class: 'th-actions' }, join, follow) : null,
      menu.el),
    h('div', { class: 'th-under' },
      rail.__jumpWho,
      guestsBadge(t, gateway),
      threadTagsHead(t, { skipScope: true }),
      h('span', { class: 'thread-essence', text: threadEssence(t) }),
      rail.__jumpDocs),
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
}

/**
 * The cards of the right column.
 * @param {RailElement} rail
 * @param {ThreadDetail} t
 * @param {ReturnType<typeof headActions>} actions
 */
export function fillRail(rail, t, { openTeam, goalEdit, menu }) {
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
