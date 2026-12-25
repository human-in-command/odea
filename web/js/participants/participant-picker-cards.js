/*
 * Odea v2 — participant-picker-cards.js: the "Open sessions" and "People" catalogues of
 * the participant picker modal (see participant-picker.js): raw cards, avatars and groups.
 *
 * Native ES module, no build tool; wired by participant-picker-catalog.js.
 */

/** @typedef {import('./participant-picker-pure.js').CandidateRow} CandidateRow */
/** @typedef {import('./participant-picker.js').PickerContext} PickerContext */

/**
 * A candidate card of the two catalogues.
 * @typedef {object} Card
 * @property {CandidateRow} c
 * @property {string} ref
 * @property {string} title
 * @property {string} subtitle
 * @property {string | null} [repo]
 * @property {string | null} [tool]
 * @property {string} machine
 * @property {boolean} human
 * @property {boolean} [ready]
 * @property {number | null} session_id
 * @property {string | null} unavailable
 * @property {string | null} warning
 */

/** @typedef {{ vivantes: Card[], sans: Card[], pretes: Card[], humains: Card[] }} CardGroups */

/**
 * What an avatar is drawn from: a card, or the chip of a chosen line.
 * @typedef {{ init?: string, title?: string, human?: boolean, session_id?: number | null }} Avatar
 */

import { noticeText, tp } from '../i18n/i18n-pure.js';
import { unreadSentence } from '../core/unread-pure.js';
import { clear, h, hasRepo, HUMAN_TYPE, doSessionName, toolName } from '../core/core.js';
import { formatAgentAddress } from './agent-address-pure.js';
import { working } from '../activity/activity.js';
import {
  agentName, filterCards, inviteCards as cardsGuest, noSessionFold, sessionInitials,
  splitSessionsByRepo,
} from '../machines/machines-pure.js';

export const isHumanType = (/** @type {string | null | undefined} */ t) => t === HUMAN_TYPE;

/** @param {CandidateRow} c */
const underOf = (c) => {
  if (isHumanType(c.agent_type)) return [hasRepo(c.repo) ? c.repo : null, tp('cp.human')].filter(Boolean).join(' · ');
  const addr = formatAgentAddress(c, { includeId: false });
  return [hasRepo(c.repo) ? c.repo : null, addr || toolName(c.agent_type)].filter(Boolean).join(' · ') || c.machine || '';
};

/**
 * The cards of the candidates last read, before any filter or grouping.
 * @param {PickerContext} ctx
 * @returns {Card[]}
 */
export function rawCards(ctx) {
  const scoped = ctx.latest;
  /** @type {Card[]} */
  const out = [];
  for (const c of (scoped && scoped.sessions) || []) {
    out.push({
      c, ref: c.ref, title: doSessionName(c), subtitle: underOf(c),
      repo: hasRepo(c.repo) ? c.repo : null, tool: toolName(c.agent_type),
      machine: c.machine, human: false, session_id: c.session_id,
      unavailable: null, warning: noticeText(c.warning_code),
    });
  }
  for (const c of (scoped && scoped.agents) || []) {
    out.push({
      c, ref: c.ref, title: isHumanType(c.agent_type) ? doSessionName(c) : agentName(c),
      subtitle: underOf(c), repo: hasRepo(c.repo) ? c.repo : null,
      tool: isHumanType(c.agent_type) ? null : toolName(c.agent_type),
      machine: c.machine, human: isHumanType(c.agent_type), session_id: null,
      unavailable: noticeText(c.unavailable_code) || null, warning: noticeText(c.warning_code),
    });
  }
  for (const o of (scoped && scoped.teamAgents) || []) {
    out.push({
      c: { agent_type: o.humain ? 'human' : null }, ref: o.ref, title: o.libelle,
      subtitle: o.humain ? tp('cp.human') : tp('cp.lent_agent'),
      machine: '', human: !!o.humain, ready: !o.humain, session_id: null,
      unavailable: o.actif ? null : tp('cp.lent_silent'), warning: null,
    });
  }
  return out;
}

/** @param {Avatar} x @param {boolean} lg */
export function avatar(x, lg) {
  return h('span', {
    class: 'fp-av' + (lg ? ' lg' : '') + (x.init === undefined && x.session_id != null && working(x.session_id) ? ' on' : ''),
    'aria-hidden': 'true',
    text: x.init !== undefined ? x.init : x.human ? '⊙' : sessionInitials(x.title),
  });
}

/** @param {PickerContext} ctx @param {Card} x */
function toggleCard(ctx, x) {
  const { lines, inTeam } = ctx;
  const i = lines.findIndex((l) => l.ref === x.ref);
  if (i >= 0) { lines.splice(i, 1); ctx.paintAll(); return; }
  ctx.setLine({
    state: x.session_id == null && !x.human && !x.ready ? 'poste' : 'existante',
    title: x.ready || (inTeam && x.human) ? x.title : '',
    ref: x.ref, c: x.c, machine: x.machine,
    tool: x.c ? x.c.agent_type || '' : '', role: '',
  });
  ctx.paintAll();
}

/** @param {PickerContext} ctx @param {Card} x */
function card(ctx, x) {
  const taken = ctx.lines.some((l) => l.ref === x.ref);
  const off = !!x.unavailable;
  return h('button', {
    type: 'button', class: 'fp-card' + (taken ? ' taken' : '') + (off ? ' off' : ''),
    'aria-pressed': taken ? 'true' : 'false', disabled: off,
    title: off ? x.ready ? x.unavailable : `${x.ref} — ${x.unavailable}` : [x.ref, x.warning].filter(Boolean).join('\n'),
    onclick: () => toggleCard(ctx, x),
  },
  avatar(x, true),
  h('span', { class: 'fp-card-t' },
    h('span', { class: 'fp-card-r', text: (x.warning ? '⚠ ' : '') + x.title }),
    h('span', { class: 'fp-card-s', text: x.subtitle })),
  h('span', { class: 'fp-ck', 'aria-hidden': 'true', text: taken ? '✓' : '' }));
}

/**
 * @param {PickerContext} ctx @param {string} label @param {string | null} note
 * @param {Card[]} xs @param {string} [cls]
 */
function cardsGroup(ctx, label, note, xs, cls = '') {
  if (!xs.length) return null;
  return h('div', { class: 'fp-grp' + (cls ? ` ${cls}` : '') },
    h('div', { class: 'fp-grp-t' },
      h('span', { class: 'fp-grp-n', text: label }),
      h('span', { class: 'fp-grp-m', text: String(xs.length) })),
    note ? h('div', { class: 'fp-caption', text: note }) : null,
    h('div', { class: 'fp-cards' }, xs.map((x) => card(ctx, x))));
}

/** @param {PickerContext} ctx @param {Card[]} xs */
function groupWithoutSession(ctx, xs) {
  if (!xs.length) return null;
  const folded = noSessionFold(ctx.withoutOpen, ctx.filter);
  const head = h('button', {
    type: 'button', class: 'fp-grp-t fp-grp-toggle',
    'aria-expanded': folded ? 'false' : 'true',
    onclick: () => { ctx.withoutOpen = !ctx.withoutOpen; updateCards(ctx); },
  },
  h('span', { class: 'fp-grp-n', text: tp('cp.idle_agents') }),
  h('span', { class: 'fp-grp-m', text: String(xs.length) }),
  h('span', { class: 'fp-grp-chevron', 'aria-hidden': 'true', text: folded ? '▸' : '▾' }));
  if (folded) return h('div', { class: 'fp-grp sans' }, head);
  return h('div', { class: 'fp-grp sans' }, head,
    h('div', { class: 'fp-caption', text: tp('cp.idle_agents_hint') }),
    h('div', { class: 'fp-cards' }, xs.map((x) => card(ctx, x))));
}

/** @param {PickerContext} ctx @param {CardGroups} g */
function paintSessions(ctx, g) {
  const { zoneSessions } = ctx;
  const unreadNote = unreadSentence(ctx.latest?.unread);
  if (unreadNote) zoneSessions.appendChild(h('div', { class: 'error-line', role: 'status', text: unreadNote }));
  const refStart = ctx.referenceRepo();
  const { duDepot: ofRepo, autres: others } = splitSessionsByRepo(g.vivantes, refStart);
  if (!g.vivantes.length && !g.sans.length) {
    zoneSessions.appendChild(h('div', {
      class: 'fp-empty',
      text: ctx.filter ? tp('cp.no_match') : tp('cp.no_other'),
    }));
  } else {
    zoneSessions.append(...[
      ofRepo.length ? cardsGroup(ctx, tp('cp.sessions_on', { depot: refStart }), tp('cp.same_project'), ofRepo, 'contexte') : null,
      cardsGroup(ctx, ofRepo.length ? tp('cp.other_open_sessions') : tp('cp.open_sessions'), tp('cp.green_ring'), others),
      groupWithoutSession(ctx, g.sans),
    ].filter(Boolean));
  }
}

/** @param {PickerContext} ctx */
export function updateCards(ctx) {
  const { zoneSessions, peopleZone, created, inTeam } = ctx;
  clear(zoneSessions);
  clear(peopleZone);
  if (ctx.pendingWait) {
    zoneSessions.appendChild(h('div', { class: 'fp-empty', text: ctx.pendingWait }));
    peopleZone.appendChild(h('div', { class: 'fp-empty', text: ctx.pendingWait }));
    return;
  }
  // The grouping keeps the cards themselves: their own fields survive it.
  const allOnes = /** @type {CardGroups} */ (cardsGuest(rawCards(ctx)));
  paintSessions(ctx, /** @type {CardGroups} */ (filterCards(allOnes, ctx.filter)));

  if (!allOnes.humains.length && !allOnes.pretes.length) {
    peopleZone.appendChild(h('div', {
      class: 'fp-empty',
      text: created
        ? tp('cp.no_human')
        : inTeam ? tp('cp.all_team') : tp('cp.all_humans'),
    }));
  } else {
    peopleZone.append(...[
      cardsGroup(ctx, inTeam ? tp('ppl.team_people') : tp('cp.people'), tp('cp.humans_hint'), allOnes.humains),
      cardsGroup(ctx, tp('ppl.agents_available'), null, allOnes.pretes),
    ].filter(Boolean));
  }
}

/**
 * Builds the filter field and the two zones, and puts them on the context.
 * @param {PickerContext} ctx
 */
export function buildCatalogZones(ctx) {
  const cardsQ = /** @type {HTMLInputElement} */ (h('input', {
    type: 'search', class: 'ppl-add-sel fp-filter',
    placeholder: tp('cp.filter_sessions_ph'),
    'aria-label': tp('cp.filter_sessions'),
  }));
  const zoneSessions = /** @type {HTMLElement} */ (h('div', { class: 'fp-zone' }));
  const peopleZone = /** @type {HTMLElement} */ (h('div', { class: 'fp-zone' }));
  cardsQ.addEventListener('input', () => { ctx.filter = cardsQ.value; updateCards(ctx); });
  ctx.cardsQ = cardsQ;
  ctx.zoneSessions = zoneSessions;
  ctx.peopleZone = peopleZone;
}
