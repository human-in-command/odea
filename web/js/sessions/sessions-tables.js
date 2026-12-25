
import { tn, tp } from '../i18n/i18n-pure.js';
import { modelPill } from '../participants/model-pure.js';
import { ago, modelBadge, h, doSessionName, textPresence, viewText, when } from '../core/core.js';
import { menuButton, openThreads } from './session-actions.js';
import { hibernatedBadge } from './warm-hibernate-pure.js';
import { blockedText } from '../core/core-pure.js';
import { sessionAnswerLine, sessionAnswerState } from './session-answer-pure.js';
import { activitySession } from '../activity/activity.js';
import { duration, timePart } from '../activity/activity-pure.js';
import { isOpen, shownState, groupOpen, groupByMachine, workGauge,
  regroup, contextText, sessionUsageText, sessionUsageTitle } from './sessions-pure.js';
import { contextCell } from './sessions-context-pure.js';
import { V2_STATE, allSlot, contextMarker, endLabel, greyedMeta, linksThreads, nameTitle,
  originTitle, pct, repo, repoBaseValue, ring, sessionSlot, tags } from './sessions-shared.js';

/** @typedef {import('./sessions-shared.js').SessionRow} SessionRow */
/** @typedef {import('./sessions-shared.js').ViewContext} ViewContext */

/**
 * @typedef {{ cle: string, titre: string, lignes: SessionRow[] }} MachineGroup
 */

/**
 * @param {boolean} terminated
 * @returns {HTMLElement}
 */
function header(terminated) {
  const cols = terminated
    ? ['', tp('ss.col_session'), tp('ss.col_ended_at'), tp('ss.col_usage'), tp('ss.col_repo_model'), '']
    : ['', tp('ss.col_session'), tp('ss.col_state'), tp('ss.gauge_ctx'), tp('ss.col_usage'), tp('ss.gauge_work'), tp('ss.col_repo_model'), tp('ss.col_open_threads'), ''];
  return h('div', { class: 'ss-l ss-head', role: 'row' }, cols.map((c) => h('span', { role: 'columnheader', text: c })));
}

/**
 * @param {ViewContext} ctx
 * @returns {{ openList: (lines: SessionRow[]) => HTMLElement, hibernatedTable: (lines: SessionRow[]) => HTMLElement, terminatedTable: (lines: SessionRow[]) => HTMLElement }}
 */
export function createSessionTables(ctx) {
  return {
    openList: (lines) => openList(ctx, lines),
    hibernatedTable: (lines) => hibernatedTable(ctx, lines),
    terminatedTable: (lines) => terminatedTable(ctx, lines),
  };
}

/**
 * @param {ViewContext} ctx
 * @param {SessionRow[]} lines
 * @returns {HTMLElement}
 */
function openList(ctx, lines) {
  const { box, e } = allSlot(lines, tp('ss.select_all'), ctx);
  return h('div', { class: 'ss-list surface', role: 'table', 'aria-label': tp('ss.open_table_aria') },
    h('div', { class: 'ss-list-h' },
      h('label', { class: 'ss-all' }, box, h('span', { text: tp('ss.select_all') }),
        h('span', { class: 'ss-all-n', text: e.cochables ? tp('ss.n_of_m', { n: e.cochees, m: e.cochables }) : tp('ss.nothing_to_select') })),
      h('span', { class: 'pt-fill' }), ctx.getSilentOnes().button),
    header(false),
    regroup(lines) ? groupByMachine(lines).map((g) => machineGroup(ctx, g)) : openBlock(ctx, lines));
}

/**
 * @param {ViewContext} ctx
 * @param {SessionRow[]} lines
 * @returns {unknown[]}
 */
function openBlock(ctx, lines) {
  const g = groupOpen(lines);
  return [g.joignables.map((s) => openLine(ctx, s)),
    g.injoignables.length ? h('div', { class: 'ss-under', role: 'row' },
      h('span', { role: 'cell', text: tp('ss.unreach_sep', { n: g.injoignables.length }) })) : null,
    g.injoignables.map((s) => openLine(ctx, s))];
}

/**
 * @param {ViewContext} ctx
 * @param {MachineGroup} g
 * @returns {HTMLElement}
 */
function machineGroup(ctx, g) {
  const { box, e } = allSlot(g.lignes, tp('ss.select_host', { titre: g.titre }), ctx);
  const det = h('details', { class: 'ss-grp', open: isOpen(ctx.getFolded(), g.cle), dataset: { cle: g.cle } },
    h('summary', { class: 'ss-grp-t' }, box,
      h('span', { class: 'ss-grp-name', text: g.titre }),
      h('span', { class: 'ss-grp-n', text: tn('ss.n_sessions', g.lignes.length) }),
      e.cochees ? h('span', { class: 'ss-grp-sel', text: tn('ss.n_selected', e.cochees) }) : null),
    openBlock(ctx, g.lignes));
  det.addEventListener('toggle', () => ctx.onToggleFold(g.cle, det.open));
  return det;
}

/**
 * @param {ViewContext} ctx
 * @param {SessionRow} s
 * @returns {HTMLElement}
 */
function openLine(ctx, s) {
  const fo = openThreads(s);
  const act = s.last_activity || { at: null, source: null };
  const e = shownState(s);
  const unreachable = e === 'injoignable';
  // Unreachable: "seen" shows last sign of life (Network rule), not last turn or message.
  const actTxt = unreachable ? viewText(s) : act.at ? ago(act.at) : '—';
  const actTitle = unreachable ? tp('ss.last_seen_tip')
    : act.at ? `${when(act.at)} (${act.source === 'turn' ? tp('ss.src_turn')
      : act.source === 'message' ? tp('ss.src_message') : tp('ss.src_start')})` : '';
  const p = pct(s);
  const m = s.metrics;
  const { em, max, classCtx, ctxTxt, title: ctxTitle } = contextCell(m, unreachable, p);
  const presence = unreachable ? null : textPresence(s);
  const blocking = blockedText(s);
  const answer = sessionAnswerLine(s.answer);
  // Open session that will not answer shows why in its state, not "Available".
  const saidState = blocking ? tp('ss.delivery_blocked') : (!unreachable && sessionAnswerState(s.answer)) || V2_STATE[e];
  const aT = activitySession(s.id);
  const mpill = modelPill(s.model, s.effort, s);
  const jt = workGauge(aT ? timePart(aT) : null);
  const usageText = sessionUsageText(s);
  if (aT && aT.last_hour && Number.isFinite(aT.last_hour.working_seconds)) jt.titre = tp('ss.worked_dur', { d: duration(aT.last_hour.working_seconds) });
  return h('div', { class: `ss-l st-${e}` + (ctx.selected.has(s.id) ? ' sel' : '') + (ctx.checkable(s) ? '' : ' fige'),
    role: 'row', dataset: { id: String(s.id) } },
  h('span', { class: 'ss-c-slot' }, sessionSlot(s, ctx)),
  h('div', { class: 'ss-who' }, ring(s),
    h('div', { class: 'ss-who-t' },
      h('b', { class: 'ss-name', title: nameTitle(s) }, doSessionName(s), contextMarker(s)),
      h('small', { class: 'ss-neutral', title: originTitle(s),
        text: greyedMeta(s, unreachable ? actTxt : tp('ss.started_ago', { ago: ago(s.started_at) })) }),
      h('small', { class: 'ss-neutral-m', text: [repo(s), mpill ? [mpill.modele, mpill.effort].filter(Boolean).join(' · ') : null]
        .filter(Boolean).join(' · ') }),
      blocking ? h('small', { class: 'ss-blocked', text: blocking }) : null,
      answer ? h('small', { class: 'ss-blocked', text: answer }) : null,
      presence ? h('small', { class: 'ss-presence', text: presence }) : null,
      tags(s, false, ctx.endRequested))),
  h('div', { class: 'ss-c-state' }, h('b', { text: saidState }),
    h('small', { title: actTitle, text: actTxt })),
  h('div', { class: `ss-c-ctx ${classCtx}`,
    title: ctxTitle },
  ctxTxt, max && (em === 'mesuree') && !unreachable ? h('small', { text: tp('ss.of_max', { max }) }) : null),
  h('div', { class: 'ss-c-usage', title: sessionUsageTitle(s) }, usageText || '—'),
  h('div', { class: `ss-c-trav ${jt.niveau}`, title: jt.titre, text: jt.texte }),
  h('div', { class: 'ss-c-repo' }, h('b', { class: repoBaseValue(s.repo) ? 'teinte' : '',
    style: repoBaseValue(s.repo) ? `--c:${repoBaseValue(s.repo)}` : null, text: repo(s) }),
  modelBadge(s.model, s.effort, s)),
  h('div', { class: 'ss-c-threads' }, ...linksThreads(fo, 2)),
  h('span', { class: 'ss-c-menu' }, menuButton(doSessionName(s), () => ctx.actionsList(s))),
  h('div', { class: 'ss-mob' },
    h('div', { class: 'ss-mob-l' }, h('span', { class: 'e', text: saidState }), h('span', { text: actTxt }),
      usageText ? h('span', { class: 'm', title: sessionUsageTitle(s), text: usageText }) : null,
      unreachable ? null : h('span', { class: 'm', text: tp('ss.mob_ctx', { v: contextText(m) }) }),
      unreachable ? null : h('span', { class: 'm', text: tp('ss.mob_work', { v: jt.texte }) })),
    unreachable || !fo.length ? null : h('div', { class: 'ss-c-threads' }, ...linksThreads(fo, 1))));
}

/**
 * @param {ViewContext} ctx
 * @param {SessionRow[]} lines
 * @returns {HTMLElement}
 */
function hibernatedTable(ctx, lines) {
  if (!lines.length) return ctx.nothing(tp(ctx.narrowed() ? 'wh.empty_search' : 'wh.empty'));
  const cols = ['', tp('ss.col_session'), tp('wh.col_hibernated_at'), tp('ss.col_repo_model'), ''];
  return h('div', { class: 'ss-list surface terminees hibernees', role: 'table', 'aria-label': tp('wh.table_aria') },
    h('div', { class: 'ss-l ss-head', role: 'row' }, cols.map((c) => h('span', { role: 'columnheader', text: c }))),
    lines.map((s) => hibernatedLine(ctx, s)));
}

/**
 * @param {ViewContext} ctx
 * @param {SessionRow} s
 * @returns {HTMLElement}
 */
function hibernatedLine(ctx, s) {
  const badge = hibernatedBadge(s);
  const fo = openThreads(s);
  const hibAt = s.ended_at || s.last_seen_at;
  return h('div', { class: 'ss-l terminee hibernee st-hibernee', role: 'row', dataset: { id: String(s.id) } },
    h('span', { class: 'ss-c-slot' }),
    h('div', { class: 'ss-who' }, ring(s),
      h('div', { class: 'ss-who-t' },
        h('div', { class: 'ss-hib-head' },
          h('b', { class: 'ss-name', title: nameTitle(s), text: doSessionName(s) }),
          badge ? h('span', { class: 'ss-hib-badge', title: badge.tip, text: badge.text }) : null),
        h('small', { class: 'ss-neutral', title: originTitle(s), text: greyedMeta(s, null) }),
        badge ? h('small', { class: 'ss-hib-wake', text: badge.wakeNote }) : null,
        fo.length ? h('div', { class: 'ss-c-threads ss-hib-threads' }, ...linksThreads(fo, 3)) : null,
        h('small', { class: 'ss-neutral-m', text: [repo(s), hibAt ? tp('wh.since', { quand: when(hibAt) }) : null].filter(Boolean).join(' · ') }))),
    h('div', { class: 'ss-c-act' }, hibAt ? when(hibAt) : '—', h('small', { text: tp('wh.col_wake') })),
    h('div', { class: 'ss-c-repo' }, h('b', { text: repo(s) }), modelBadge(s.model, s.effort, s)),
    h('span', { class: 'ss-c-menu' }, menuButton(doSessionName(s), () => ctx.actionsList(s))));
}

/**
 * @param {ViewContext} ctx
 * @param {SessionRow[]} lines
 * @returns {HTMLElement}
 */
function terminatedTable(ctx, lines) {
  if (!lines.length) return ctx.nothing(tp(ctx.narrowed() ? 'ss.empty_ended_search' : 'ss.empty_ended'));
  const visible = lines.slice(0, ctx.getEndedPage() * ctx.endedPageSize);
  const remainder = lines.length - visible.length;
  return h('div', { class: 'ss-ended-paged' },
    h('div', { class: 'ss-list surface terminees', role: 'table', 'aria-label': tp('ss.ended_table_aria') },
      header(true), visible.map((s) => terminatedLine(ctx, s))),
    remainder > 0 ? h('button', { class: 'ss-more', type: 'button', text: tn('ss.plus_more', remainder),
      onclick: () => ctx.onMoreEnded() }) : null);
}

/**
 * @param {ViewContext} ctx
 * @param {SessionRow} s
 * @returns {HTMLElement}
 */
function terminatedLine(ctx, s) {
  const txtEnd = endLabel(s.end_reason);
  const usageText = sessionUsageText(s);
  return h('div', { class: 'ss-l terminee st-terminee', role: 'row', dataset: { id: String(s.id) } },
    h('span', { class: 'ss-c-slot' }),
    h('div', { class: 'ss-who' }, ring(s),
      h('div', { class: 'ss-who-t' },
        h('b', { class: 'ss-name', title: nameTitle(s), text: doSessionName(s) }),
        h('small', { class: 'ss-neutral', title: originTitle(s), text: greyedMeta(s, null) }),
        h('small', { class: 'ss-neutral-m', text: [repo(s), usageText, `${txtEnd} ${when(s.ended_at)}`]
          .filter((x) => x != null && x !== '').join(' · ') }))),
    h('div', { class: 'ss-c-act' }, when(s.ended_at), s.end_reason === 'detached' ? null : h('small', { text: txtEnd })),
    h('div', { class: 'ss-c-usage', title: sessionUsageTitle(s) }, usageText || '—'),
    h('div', { class: 'ss-c-repo' }, h('b', { text: repo(s) }), modelBadge(s.model, s.effort, s)),
    h('span', { class: 'ss-c-menu' }, menuButton(doSessionName(s), () => ctx.actionsList(s))));
}
