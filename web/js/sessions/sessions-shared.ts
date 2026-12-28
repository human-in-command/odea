import type { SessionUiSessionItem, Reply } from '../../../tests/front/types/api.generated.js';
import type { SessionLine } from './session-row-pure.ts';
import type { SessionOpenThread } from './session-actions-pure.ts';
import type { sessionsSilent } from '../for-you/for-you.js';
import type { MenuItemSpec } from '../core/menu-pure.js';
import type { Takeovers } from '../core/tints-pure.js';

import { tp } from '../i18n/i18n-pure.js';
import { SESSION_STATE, clearTints, h, hasRepo, doSessionName, sessionStyle, textPresence, tag,
  toolName } from '../core/core.js';
import { formatAgentAddress } from '../participants/agent-address-pure.ts';
import { endEffect, endText } from './session-actions.ts';
import { handoffTag, noHandoffCause, successorOf } from './handoff-pure.ts';
import { tags as autoTags } from './auto-handoff-pure.ts';
import { hibernatedContextView, isHibernatedSession } from './warm-hibernate-pure.ts';
import { sessionInitials } from '../machines/machines-pure.ts';
import { blockedText } from '../core/core-pure.js';
import { repoBase } from '../core/tints-pure.js';
import { activitySession } from '../activity/activity.ts';
import { duration, timePart } from '../activity/activity-pure.ts';
import { toggleSelection, shownState, selectionState, endException, shortenedThreads,
  contextTooLarge, ALERT_THRESHOLD, contextGauge, workGauge, ringLevel, maxText } from './sessions-pure.ts';
import { identityProofKey } from './session-identity-pure.ts';

export { END_KEYS, endLabel } from './sessions-pure.ts';

export type SessionItem = SessionUiSessionItem;
export type OverviewReply = Reply<'GET /api/v3/ui/overview'>;
export type { SessionOpenThread };
export type SilentOnes = ReturnType<typeof sessionsSilent>;
export type StripElement = HTMLElement & { focusGeste: () => void };

/** A row of the Sessions list as the screens read it (see session-row-pure.ts). */
export type SessionRow = SessionLine;

export type ViewContext = {
  selected: Set<number>;
  expanded: Set<string>;
  checkable: (s: SessionRow) => boolean;
  endRequested: (s: SessionRow) => boolean;
  columnMax: () => number;
  narrowed: () => boolean;
  nothing: (text: string) => HTMLElement;
  endedPageSize: number;
  getOneColumn: () => string;
  getManyMachines: () => boolean;
  getSortBy: () => string;
  getSetView: () => OverviewReply | null;
  getSilentOnes: () => SilentOnes;
  getStripEl: () => StripElement | null;
  getFolded: () => Set<string>;
  getEndedPage: () => number;
  onToggleFold: (key: string, open: boolean) => void;
  onMoreEnded: () => void;
  render: () => void;
  actionsList: (s: SessionRow) => Promise<{ title: string, items: Array<MenuItemSpec | '-'> }>;
  openStrip: (el: StripElement) => void;
  closeStrip: () => void;
  reread: () => void;
  afterEnd: (results: unknown) => void;
};

export type SelectionState = { etat: string, cochables: number, cochees: number };

export const V2_STATE: Record<string, string> = {
  get ecoute() { return SESSION_STATE.ecoute; },
  get occupee() { return SESSION_STATE.occupee; },
  get sans_reponse() { return SESSION_STATE.sans_reponse; },
  get injoignable() { return SESSION_STATE.injoignable; },
  get tour() { return tp('ss.state_turn'); },
  get passation() { return tp('core.st_passation'); },
};

export const CAUSE: Record<string, string> = {
  get injoignable() { return tp('ss.reason_unreach'); },
  get sans_fil() { return tp('ss.reason_no_thread'); },
};

let slots: Map<string, number> = new Map();
let colors: Map<string, string> = new Map();

export function setSessionPalette(nextSlots: Map<string, number>, nextColors: Map<string, string>) {
  slots = nextSlots;
  colors = nextColors;
}

export const pct = (s: SessionRow | null | undefined): number | null => (s && s.metrics && s.metrics.percent != null ? s.metrics.percent : null);

export const repoBaseValue = (repoName: string): string | number | null => (slots.has(repoName) ? repoBase({ slot: slots.get(repoName), hex: colors.get(repoName) }) : null);

export function setTints(takeovers?: Takeovers | null, shades?: Record<string, number> | null) {
  clearTints({ slots: Object.fromEntries(slots), colors: Object.fromEntries(colors), takeovers: takeovers || {}, shades: shades || {} });
}

export function dotted(items: unknown[]): unknown[] {
  return items.filter(Boolean).flatMap((x, i) => (i ? [' · ', x] : [x]));
}

export function repo(s: SessionRow): string {
  return hasRepo(s.repo) ? s.repo : tp('ss.no_repo');
}

export function greyedMeta(s: SessionRow, next: string | null): string {
  const addr = formatAgentAddress(s, { includeId: false })
    || [s.machine || '—', toolName(s.tool || s.agent_type)].filter(Boolean).join(' · ');
  return [addr,
    s.origin && s.origin.agora ? tp('ss.origin_launched') : tp('ss.origin_external'), successorOf(s), next].filter(Boolean).join(' · ');
}

export function originTitle(s: SessionRow): string {
  if (!s.origin || !s.origin.agora) return tp('ss.origin_external_tip');
  // The sessions view carries no action id (origin is {agora} only): never print "undefined".
  if (s.origin.action_id == null) return tp('ss.origin_launched_tip');
  return s.origin.requester
    ? tp('ss.origin_agora_by', { id: s.origin.action_id, par: s.origin.requester })
    : tp('ss.origin_agora', { id: s.origin.action_id });
}

export function nameTitle(s: SessionRow): string {
  const addr = formatAgentAddress(s, { shortModel: false });
  const ref = `${s.handle}#${s.code} · ${tp('ss.session_n', { id: s.id })}`;
  const identity = identityProofKey(s.identity_proof);
  return [addr || ref, addr ? ref : null, blockedText(s), s.waiting, textPresence(s),
    originTitle(s), identity ? tp(identity) : null].filter(Boolean).join('\n');
}

// Hide default "wakes automatically" norm; show only non-ordinary waiting states.
const ORDINARY_WAITINGS = new Set([
  'wakes automatically on every message',
  'se réveille seul à chaque message',
]);

export function waitingLine(s: SessionRow): HTMLElement | null {
  return s.waiting && !ORDINARY_WAITINGS.has(String(s.waiting))
    ? h('small', { class: 'ss-waiting', text: String(s.waiting) }) : null;
}

export function contextMarker(s: SessionRow): HTMLElement | null {
  return contextTooLarge(s)
    ? h('i', { class: 'ss-alert', role: 'img', 'aria-label': tp('ss.ctx_over_alert', { seuil: ALERT_THRESHOLD }),
      title: tp('ss.ctx_over_alert', { seuil: ALERT_THRESHOLD }) }) : null;
}

export type Gauge = { nom: string, niveau: string, texte: string, titre: string, part: number };

function namedGauge(kind: string, j: Gauge): HTMLElement {
  return h('span', { class: `ss-jg ${kind} ${j.niveau}`, title: j.titre, role: 'img',
    'aria-label': `${j.nom} ${j.texte}` },
  h('span', { class: 'ss-jg-n', text: j.nom }),
  h('span', { class: 'ss-jg-b', 'aria-hidden': 'true' }, h('i', { style: `width:${Math.round(j.part * 1000) / 10}%` })),
  h('span', { class: 'ss-jg-v', text: j.texte }));
}

export function gauges(s: SessionRow): Array<HTMLElement | null> | null {
  // A hibernated session holds only its handoff note: no live context share (#1039).
  if (isHibernatedSession(s)) return [namedGauge('contexte', hibernatedContextView())];
  if (shownState(s) === 'injoignable') return null;
  const a = activitySession(s.id);
  const jt = workGauge(a ? timePart(a) : null);
  if (a && a.last_hour && Number.isFinite(a.last_hour.working_seconds)) {
    jt.titre = tp('ss.worked_dur', { d: duration(a.last_hour.working_seconds) });
  }
  const m = s.metrics;
  const jc = contextGauge(m);
  if (m && m.context_max && jc.part) jc.titre += `\n${tp('ss.window_of', { max: maxText(m.context_max) })}`;
  return [jc.niveau !== 'inconnu' ? namedGauge('contexte', jc) : null, jt.niveau !== 'inconnu' ? namedGauge('travail', jt) : null];
}

export function tags(s: SessionRow, short: boolean, endRequested: (s: SessionRow) => boolean): HTMLElement | null {
  const e = endEffect(s);
  const l: HTMLElement[] = [];
  if (endRequested(s)) l.push(tag(short ? tp('ss.tag_end_req_short') : tp('ss.tag_end_req_long'), 'ok', e.long));
  else if (endException(e.mode)) l.push(tag(short ? tp('ss.tag_odea_only') : endException(e.mode), 'nonoff', e.long));
  else if (!e.actif) l.push(tag(short ? tp('ss.tag_cant_end') : tp('ss.end_prefix', { texte: endText(e) }), 'nonoff', endText(e)));
  const r = handoffTag(s.handoff);
  if (r) l.push(tag(r.texte, 'nonoff', r.titre));
  for (const a of autoTags(s)) l.push(tag(a.texte, 'nonoff', a.titre));
  if (s.compaction_requested != null) {
    l.push(tag(tp('ss.tag_compact'), 'nonoff', tp('ss.tag_compact_tip')));
  }
  return l.length ? h('span', { class: 'ss-tags' }, l) : null;
}

export function ring(s: SessionRow): HTMLElement {
  const hib = isHibernatedSession(s);
  const p = (s.ended_at || hib) ? null : pct(s);
  const e = hib ? 'hibernee' : s.ended_at ? 'terminee' : shownState(s);
  const base = repoBaseValue(s.repo);
  const c = base && s.code ? `--c:${base};${sessionStyle(s.code, s.repo)}` : null;
  const state = hib ? tp('wh.badge') : s.ended_at ? tp('ss.fin_ended') : V2_STATE[e];
  return h('span', { class: `ss-o ${ringLevel(p)}${c ? ' teinte' : ''}`, style: `--p:${p ?? 0}${c ? `;${c}` : ''}`,
    role: 'img', 'aria-label': p != null ? `${state}, ${tp('ss.ctx_pct', { p })}` : state,
    title: p != null ? `${state} · ${tp('ss.ctx_pct', { p })}` : `${state} · ${tp('ss.ctx_unmeasured_tip')}` },
  h('span', { class: 'ss-o-i', text: sessionInitials(doSessionName(s)) }),
  h('i', { class: `ss-o-e ${e}` }));
}

export function linksThreads(fo: SessionOpenThread[], max: number): Array<HTMLElement | null> {
  if (!fo.length) return [h('span', { class: 'ss-aucun', text: tp('ss.no_open_thread') })];
  const { visibles: visible, reste: remainder } = shortenedThreads(fo, max);
  return [...visible.map((f: SessionOpenThread) => h('a', { class: 'ss-thread', href: `/threads/${f.id}`, title: `#${f.id} ${f.subject}` },
    h('span', { text: f.subject || tp('ss.thread_n', { id: f.id }) }))), remainder ? h('span', { class: 'ss-threads-more', text: `+${remainder}` }) : null];
}

export function allSlot(lines: SessionRow[], label: string, ctx: ViewContext): { box: HTMLInputElement, e: SelectionState } {
  const e: SelectionState = selectionState(lines, ctx.selected, ctx.checkable);
  const box: HTMLInputElement = h('input', { type: 'checkbox', class: 'ss-slot', checked: e.etat === 'toutes',
    disabled: !e.cochables, 'aria-label': label,
    title: e.cochables ? `${label} (${tp('ss.n_of_m', { n: e.cochees, m: e.cochables })})`
      : tp('ss.none_selectable') });
  box.indeterminate = e.etat === 'partielle';
  box.addEventListener('click', (ev) => ev.stopPropagation());
  box.addEventListener('change', () => {
    const after = toggleSelection(lines, ctx.selected, ctx.checkable);
    ctx.selected.clear();
    for (const id of after) ctx.selected.add(id);
    ctx.render();
  });
  return { box, e };
}

export function sessionSlot(s: SessionRow, ctx: ViewContext): HTMLInputElement {
  const e = endEffect(s);
  const ok = ctx.checkable(s);
  const box: HTMLInputElement = h('input', { type: 'checkbox', class: 'ss-slot', checked: ctx.selected.has(s.id),
    disabled: !ok, 'aria-label': tp('ss.select_aria', { nom: doSessionName(s) }),
    title: ok ? [e.actif ? tp('ss.end_colon', { long: e.long }) : tp('ss.end_prefix', { texte: endText(e) }),
      noHandoffCause(s) ? tp('ss.handoff_reason', { raison: noHandoffCause(s) }) : tp('ss.can_handoff')].join(' · ')
      : ctx.endRequested(s) ? tp('ss.end_already_req') : tp('ss.end_cap_prefix', { texte: endText(e) }) });
  box.addEventListener('change', () => {
    if (box.checked) ctx.selected.add(s.id); else ctx.selected.delete(s.id);
    ctx.render();
  });
  return box;
}
