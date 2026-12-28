
export type CandidateRow = import('./participant-picker-pure.ts').CandidateRow;
export type PickerContext = import('./participant-picker.ts').PickerContext;

export type Card = {
  c: CandidateRow;
  ref: string;
  title: string;
  subtitle: string;
  repo?: string | null;
  tool?: string | null;
  machine: string;
  human: boolean;
  ready?: boolean;
  session_id: number | null;
  unavailable: string | null;
  warning: string | null;
};

export type CardGroups = { vivantes: Card[], sans: Card[], pretes: Card[], humains: Card[] };

export type Avatar = { init?: string, title?: string, human?: boolean, session_id?: number | null };

import { noticeText, tp } from '../i18n/i18n-pure.ts';
import { unreadSentence } from '../core/unread-pure.ts';
import { clear, h, hasRepo, HUMAN_TYPE, doSessionName, toolName } from '../core/core.ts';
import { formatAgentAddress } from './agent-address-pure.ts';
import { working } from '../activity/activity.ts';
import {
  agentName, filterCards, inviteCards as cardsGuest, noSessionFold, sessionInitials,
  splitSessionsByRepo,
} from '../machines/machines-pure.ts';

export const isHumanType = (t: string | null | undefined) => t === HUMAN_TYPE;

const underOf = (c: CandidateRow) => {
  if (isHumanType(c.agent_type)) return [hasRepo(c.repo) ? c.repo : null, tp('cp.human')].filter(Boolean).join(' · ');
  const addr = formatAgentAddress(c, { includeId: false });
  return [hasRepo(c.repo) ? c.repo : null, addr || toolName(c.agent_type)].filter(Boolean).join(' · ') || c.machine || '';
};

export function rawCards(ctx: PickerContext): Card[] {
  const scoped = ctx.latest;
  const out: Card[] = [];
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
      c: { agent_type: o.human ? 'human' : null }, ref: o.ref, title: o.label,
      subtitle: o.human ? tp('cp.human') : tp('cp.lent_agent'),
      machine: '', human: !!o.human, ready: !o.human, session_id: null,
      unavailable: o.active ? null : tp('cp.lent_silent'), warning: null,
    });
  }
  return out;
}

export function avatar(x: Avatar, lg: boolean) {
  return h('span', {
    class: 'fp-av' + (lg ? ' lg' : '') + (x.init === undefined && x.session_id != null && working(x.session_id) ? ' on' : ''),
    'aria-hidden': 'true',
    text: x.init !== undefined ? x.init : x.human ? '⊙' : sessionInitials(x.title),
  });
}

function toggleCard(ctx: PickerContext, x: Card) {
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

function card(ctx: PickerContext, x: Card) {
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

function cardsGroup(ctx: PickerContext, label: string, note: string | null, xs: Card[], cls: string = '') {
  if (!xs.length) return null;
  return h('div', { class: 'fp-grp' + (cls ? ` ${cls}` : '') },
    h('div', { class: 'fp-grp-t' },
      h('span', { class: 'fp-grp-n', text: label }),
      h('span', { class: 'fp-grp-m', text: String(xs.length) })),
    note ? h('div', { class: 'fp-caption', text: note }) : null,
    h('div', { class: 'fp-cards' }, xs.map((x) => card(ctx, x))));
}

function groupWithoutSession(ctx: PickerContext, xs: Card[]) {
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

function paintSessions(ctx: PickerContext, g: CardGroups) {
  const { zoneSessions } = ctx;
  const unreadNote = unreadSentence(ctx.latest?.unread);
  if (unreadNote) zoneSessions.appendChild(h('div', { class: 'error-line', role: 'status', text: unreadNote }));
  const refStart = ctx.referenceRepo();
  const { ofRepo, others } = splitSessionsByRepo(g.vivantes, refStart);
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

export function updateCards(ctx: PickerContext) {
  const { zoneSessions, peopleZone, created, inTeam } = ctx;
  clear(zoneSessions);
  clear(peopleZone);
  if (ctx.pendingWait) {
    zoneSessions.appendChild(h('div', { class: 'fp-empty', text: ctx.pendingWait }));
    peopleZone.appendChild(h('div', { class: 'fp-empty', text: ctx.pendingWait }));
    return;
  }
  const allOnes = ((cardsGuest(rawCards(ctx))) as CardGroups);
  paintSessions(ctx, ((filterCards(allOnes, ctx.filter)) as CardGroups));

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

export function buildCatalogZones(ctx: PickerContext) {
  const cardsQ = ((h('input', {
    type: 'search', class: 'ppl-add-sel fp-filter',
    placeholder: tp('cp.filter_sessions_ph'),
    'aria-label': tp('cp.filter_sessions'),
  })) as HTMLInputElement);
  const zoneSessions = ((h('div', { class: 'fp-zone' })) as HTMLElement);
  const peopleZone = ((h('div', { class: 'fp-zone' })) as HTMLElement);
  cardsQ.addEventListener('input', () => { ctx.filter = cardsQ.value; updateCards(ctx); });
  ctx.cardsQ = cardsQ;
  ctx.zoneSessions = zoneSessions;
  ctx.peopleZone = peopleZone;
}
