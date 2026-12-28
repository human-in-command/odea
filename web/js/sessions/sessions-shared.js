
import { tp } from '../i18n/i18n-pure.js';
import { SESSION_STATE, h, hasRepo, doSessionName, textPresence, tag,
  toolName } from '../core/core.js';
import { formatAgentAddress } from '../participants/agent-address-pure.js';
import { endEffect, endText } from './session-actions.js';
import { handoffTag, noHandoffCause, successorOf } from './handoff-pure.js';
import { tags as autoTags } from './auto-handoff-pure.js';
import { hibernatedContextView, isHibernatedSession } from './warm-hibernate-pure.js';
import { sessionInitials } from '../machines/machines-pure.js';
import { blockedText } from '../core/core-pure.js';
import { repoBase, createTints, LIGHT_BACKGROUNDS, DARK_BACKGROUNDS, SLOT_COLORS_LIGHT, sessionFold } from '../core/tints-pure.js';
import { activitySession } from '../activity/activity.ts';
import { duration, timePart } from '../activity/activity-pure.ts';
import { toggleSelection, shownState, selectionState, endException, shortenedThreads,
  contextTooLarge, ALERT_THRESHOLD, contextGauge, workGauge, ringLevel, maxText } from './sessions-pure.js';
import { identityProofKey } from './session-identity-pure.js';

export { END_KEYS, endLabel } from './sessions-pure.js';

/** @typedef {import('../../../tests/front/types/api.generated.js').SessionUiSessionItem} SessionItem */
/** @typedef {import('../../../tests/front/types/api.generated.js').Reply<'GET /api/v3/ui/overview'>} OverviewReply */
/** @typedef {import('./session-actions-pure.js').SessionOpenThread} SessionOpenThread */
/** @typedef {ReturnType<typeof import('../for-you/for-you.js').sessionsSilent>} SilentOnes */
/** @typedef {HTMLElement & { focusGeste: () => void }} StripElement */
/** @typedef {import('../core/menu-pure.js').MenuItemSpec} MenuItemSpec */

/** A row of the Sessions list as the screens read it (see session-row-pure.js). @typedef {import('./session-row-pure.js').SessionLine} SessionRow */

/**
 * @typedef {object} ViewContext
 * @property {Set<number>} selected
 * @property {Set<string>} expanded
 * @property {(s: SessionRow) => boolean} checkable
 * @property {(s: SessionRow) => boolean} endRequested
 * @property {() => number} columnMax
 * @property {() => boolean} narrowed
 * @property {(text: string) => HTMLElement} nothing
 * @property {number} endedPageSize
 * @property {() => string} getOneColumn
 * @property {() => boolean} getManyMachines
 * @property {() => string} getSortBy
 * @property {() => OverviewReply | null} getSetView
 * @property {() => SilentOnes} getSilentOnes
 * @property {() => StripElement | null} getStripEl
 * @property {() => Set<string>} getFolded
 * @property {() => number} getEndedPage
 * @property {(key: string, open: boolean) => void} onToggleFold
 * @property {() => void} onMoreEnded
 * @property {() => void} render
 * @property {(s: SessionRow) => Promise<{ title: string, items: Array<MenuItemSpec | '-'> }>} actionsList
 * @property {(el: StripElement) => void} openStrip
 * @property {() => void} closeStrip
 * @property {() => void} reread
 * @property {(results: unknown) => void} afterEnd
 */

/**
 * @typedef {{ etat: string, cochables: number, cochees: number }} SelectionState
 */

/** @type {Record<string, string>} */
export const V2_STATE = {
  get ecoute() { return SESSION_STATE.ecoute; },
  get occupee() { return SESSION_STATE.occupee; },
  get sans_reponse() { return SESSION_STATE.sans_reponse; },
  get injoignable() { return SESSION_STATE.injoignable; },
  get tour() { return tp('ss.state_turn'); },
  get passation() { return tp('core.st_passation'); },
};

/** @type {Record<string, string>} */
export const CAUSE = {
  get injoignable() { return tp('ss.reason_unreach'); },
  get sans_fil() { return tp('ss.reason_no_thread'); },
};

/** @type {Map<string, number>} */
let slots = new Map();
/** @type {Map<string, string>} */
let colors = new Map();
// Registers reset when palette/sessions change; shades assigned by session id stay stable.
const tints = createTints((i, pal) => sessionFold(i, DARK_BACKGROUNDS, pal), DARK_BACKGROUNDS);
const lightTints = createTints((i, pal) => sessionFold(i, LIGHT_BACKGROUNDS, pal), LIGHT_BACKGROUNDS, SLOT_COLORS_LIGHT);
/** @type {string | null} */
let tintsKey = null;

/**
 * @param {Map<string, number>} nextSlots
 * @param {Map<string, string>} nextColors
 */
export function setSessionPalette(nextSlots, nextColors) {
  slots = nextSlots;
  colors = nextColors;
}

/**
 * @param {SessionRow | null | undefined} s
 * @returns {number | null}
 */
export const pct = (s) => (s && s.metrics && s.metrics.percent != null ? s.metrics.percent : null);

/**
 * @param {string} repoName
 * @returns {string | number | null}
 */
export const repoBaseValue = (repoName) => (slots.has(repoName) ? repoBase({ slot: slots.get(repoName), hex: colors.get(repoName) }) : null);

/**
 * @param {SessionRow[]} sessions
 * @param {import('../core/tints-pure.js').Takeovers | null} [takeovers]
 */
export function setTints(sessions, takeovers) {
  const withSlot = sessions.filter((s) => s.code && slots.has(s.repo)).sort((a, b) => a.id - b.id);
  const key = JSON.stringify([[...slots], [...colors], withSlot.map((s) => s.id), takeovers]);
  if (key === tintsKey) return;
  tintsKey = key;
  const t = { slots: Object.fromEntries(slots), colors: Object.fromEntries(colors), takeovers: takeovers || {} };
  tints.poser(t); lightTints.poser(t);
  for (const s of withSlot) { tints.color(s.code, s.repo); lightTints.color(s.code, s.repo); }
}

/**
 * @param {unknown[]} items
 * @returns {unknown[]}
 */
export function dotted(items) {
  return items.filter(Boolean).flatMap((x, i) => (i ? [' · ', x] : [x]));
}

/**
 * @param {SessionRow} s
 * @returns {string}
 */
export function repo(s) {
  return hasRepo(s.repo) ? s.repo : tp('ss.no_repo');
}

/**
 * @param {SessionRow} s
 * @param {string | null} next
 * @returns {string}
 */
export function greyedMeta(s, next) {
  const addr = formatAgentAddress(s, { includeId: false })
    || [s.machine || '—', toolName(s.tool || s.agent_type)].filter(Boolean).join(' · ');
  return [addr,
    s.origin && s.origin.agora ? tp('ss.origin_launched') : tp('ss.origin_external'), successorOf(s), next].filter(Boolean).join(' · ');
}

/**
 * @param {SessionRow} s
 * @returns {string}
 */
export function originTitle(s) {
  if (!s.origin || !s.origin.agora) return tp('ss.origin_external_tip');
  // The sessions view carries no action id (origin is {agora} only): never print "undefined".
  if (s.origin.action_id == null) return tp('ss.origin_launched_tip');
  return s.origin.requester
    ? tp('ss.origin_agora_by', { id: s.origin.action_id, par: s.origin.requester })
    : tp('ss.origin_agora', { id: s.origin.action_id });
}

/**
 * @param {SessionRow} s
 * @returns {string}
 */
export function nameTitle(s) {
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

/**
 * @param {SessionRow} s
 * @returns {HTMLElement | null}
 */
export function waitingLine(s) {
  return s.waiting && !ORDINARY_WAITINGS.has(String(s.waiting))
    ? h('small', { class: 'ss-waiting', text: String(s.waiting) }) : null;
}

/**
 * @param {SessionRow} s
 * @returns {HTMLElement | null}
 */
export function contextMarker(s) {
  return contextTooLarge(s)
    ? h('i', { class: 'ss-alert', role: 'img', 'aria-label': tp('ss.ctx_over_alert', { seuil: ALERT_THRESHOLD }),
      title: tp('ss.ctx_over_alert', { seuil: ALERT_THRESHOLD }) }) : null;
}

/**
 * @typedef {{ nom: string, niveau: string, texte: string, titre: string, part: number }} Gauge
 */

/**
 * @param {string} kind
 * @param {Gauge} j
 * @returns {HTMLElement}
 */
function namedGauge(kind, j) {
  return h('span', { class: `ss-jg ${kind} ${j.niveau}`, title: j.titre, role: 'img',
    'aria-label': `${j.nom} ${j.texte}` },
  h('span', { class: 'ss-jg-n', text: j.nom }),
  h('span', { class: 'ss-jg-b', 'aria-hidden': 'true' }, h('i', { style: `width:${Math.round(j.part * 1000) / 10}%` })),
  h('span', { class: 'ss-jg-v', text: j.texte }));
}

/**
 * @param {SessionRow} s
 * @returns {Array<HTMLElement | null> | null}
 */
export function gauges(s) {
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

/**
 * @param {SessionRow} s
 * @param {boolean} short
 * @param {(s: SessionRow) => boolean} endRequested
 * @returns {HTMLElement | null}
 */
export function tags(s, short, endRequested) {
  const e = endEffect(s);
  /** @type {HTMLElement[]} */
  const l = [];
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

/**
 * @param {SessionRow} s
 * @returns {HTMLElement}
 */
export function ring(s) {
  const hib = isHibernatedSession(s);
  const p = (s.ended_at || hib) ? null : pct(s);
  const e = hib ? 'hibernee' : s.ended_at ? 'terminee' : shownState(s);
  const base = repoBaseValue(s.repo);
  const c = base && s.code
    ? `--c:${base};--sess:${tints.color(s.code, s.repo)};--sess-light:${lightTints.color(s.code, s.repo)}`
    : null;
  const state = hib ? tp('wh.badge') : s.ended_at ? tp('ss.fin_ended') : V2_STATE[e];
  return h('span', { class: `ss-o ${ringLevel(p)}${c ? ' teinte' : ''}`, style: `--p:${p ?? 0}${c ? `;${c}` : ''}`,
    role: 'img', 'aria-label': p != null ? `${state}, ${tp('ss.ctx_pct', { p })}` : state,
    title: p != null ? `${state} · ${tp('ss.ctx_pct', { p })}` : `${state} · ${tp('ss.ctx_unmeasured_tip')}` },
  h('span', { class: 'ss-o-i', text: sessionInitials(doSessionName(s)) }),
  h('i', { class: `ss-o-e ${e}` }));
}

/**
 * @param {SessionOpenThread[]} fo
 * @param {number} max
 * @returns {Array<HTMLElement | null>}
 */
export function linksThreads(fo, max) {
  if (!fo.length) return [h('span', { class: 'ss-aucun', text: tp('ss.no_open_thread') })];
  const { visibles: visible, reste: remainder } = shortenedThreads(fo, max);
  return [...visible.map((/** @type {SessionOpenThread} */ f) => h('a', { class: 'ss-thread', href: `/threads/${f.id}`, title: `#${f.id} ${f.subject}` },
    h('span', { text: f.subject || tp('ss.thread_n', { id: f.id }) }))), remainder ? h('span', { class: 'ss-threads-more', text: `+${remainder}` }) : null];
}

/**
 * @param {SessionRow[]} lines
 * @param {string} label
 * @param {ViewContext} ctx
 * @returns {{ box: HTMLInputElement, e: SelectionState }}
 */
export function allSlot(lines, label, ctx) {
  /** @type {SelectionState} */
  const e = selectionState(lines, ctx.selected, ctx.checkable);
  /** @type {HTMLInputElement} */
  const box = h('input', { type: 'checkbox', class: 'ss-slot', checked: e.etat === 'toutes',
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

/**
 * @param {SessionRow} s
 * @param {ViewContext} ctx
 * @returns {HTMLInputElement}
 */
export function sessionSlot(s, ctx) {
  const e = endEffect(s);
  const ok = ctx.checkable(s);
  /** @type {HTMLInputElement} */
  const box = h('input', { type: 'checkbox', class: 'ss-slot', checked: ctx.selected.has(s.id),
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
