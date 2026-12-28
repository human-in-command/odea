import { currentAppLanguage } from '../i18n/i18n-pure.js';
import { ago, doSessionName, sessionState, textPresence } from '../core/core.ts';
import { blockedText } from '../core/core-pure.ts';
import { measuresText } from '../participants/participants.ts';
import { sessionAnswerLine } from '../sessions/session-answer-pure.ts';
import { endEffect, endText, openThreads } from '../sessions/session-actions.ts';
import { hibernatedBadge, showsHibernatedBadge } from '../sessions/warm-hibernate-pure.ts';
import { showsHandingOverBadge } from '../sessions/handoff-pure.ts';
import { teamLabel, who } from '../threads/share-pure.ts';
import { wakeupTip } from '../wakeups/wakeups-display-pure.ts';
import { agentColor } from './network-palette.js';
import { sessionsPanelSig, sharingDockSig, threadsPanelSig } from './network-panel-diff-pure.js';

/** @import {OverviewSession, OverviewThread, OverviewWindow, PanelsCtx, StripSheet} from '../../../tests/front/types/network-panels.js' */

/** @type {WeakMap<object, number>} */
const stripElIds = new WeakMap();
let stripElSeq = 0;

/** @param {StripSheet | null} strip */
function stripKeyOf(strip) {
  if (!strip) return null;
  let id = stripElIds.get(strip.el);
  if (!id) {
    id = ++stripElSeq;
    stripElIds.set(strip.el, id);
  }
  return `${strip.sid}:${id}`;
}

/**
 * @param {{ active: boolean, open: boolean, tab: string, layers: unknown,
 *   threads: Array<{ id: number, subject: string, visibility?: string | null, teamLabel?: string | null }> }} p
 * @returns {string}
 */
export function dockRenderSig(p) {
  return sharingDockSig({ ...p, lang: currentAppLanguage() });
}

/**
 * @param {OverviewSession} s
 * @param {PanelsCtx} ctx
 */
function sessionRowSig(s, ctx) {
  const hib = showsHibernatedBadge(s);
  return [
    s.session_id,
    s.code,
    hib ? 'hibernated' : showsHandingOverBadge(s) ? 'passation' : sessionState(s),
    hib ? hibernatedBadge(s)?.tip : null,
    doSessionName(s),
    agentColor(s),
    s.messages,
    (s.threads || []).length,
    s.recent || 0,
    s.recent ? ctx.recentsText(s.recent) : null,
    sessionAnswerLine(s.answer),
    blockedText(s),
    textPresence(s),
    s.metrics ? measuresText(s.metrics) : null,
    s.warning_code || null,
    s.handed_off ? ctx.relayedText(s) : null,
    (s.liaisons || []).map((t) => `${t.id}:${t.name}`).join(','),
  ];
}

/**
 * @param {{ period: string, subText: string, max: number, hidden: number, endedShown: boolean,
 *   humans: NonNullable<OverviewWindow['humans']>, sessions: OverviewSession[] }} p
 * @param {PanelsCtx} ctx
 * @returns {string}
 */
export function sessionsListRenderSig(p, ctx) {
  return sessionsPanelSig({
    lang: currentAppLanguage(),
    period: p.period,
    recentMin: 0,
    subText: p.subText,
    max: p.max,
    hidden: p.hidden,
    endedShown: p.endedShown,
    humans: p.humans.map((x) => [x.handle, ctx.humLabel(x), x.messages || 0, (x.threads || []).length,
      x.recent || 0, x.recent ? ctx.recentsText(x.recent) : null]),
    sessions: p.sessions.map((s) => sessionRowSig(s, ctx)),
  });
}

/**
 * @param {OverviewSession} s
 * @param {PanelsCtx} ctx
 * @returns {string}
 */
export function sessionSheetSig(s, ctx) {
  const ui = ctx.getOvSessUi();
  const matchUi = ui && ui.id === s.session_id ? ui : null;
  const e = matchUi ? endEffect(matchUi) : null;
  return threadsPanelSig('session', [
    currentAppLanguage(),
    ctx.periodLabel(),
    s.session_id,
    s.code,
    s.agent_handle,
    s.machine,
    s.agent_type,
    s.role,
    sessionState(s),
    sessionAnswerLine(s.answer),
    blockedText(s),
    s.model,
    s.effort,
    s.level,
    s.requested_level,
    (s.liaisons || []).map((t) => `${t.id}:${t.name}`).join(','),
    s.handed_off ? ctx.relayedText(s) : null,
    (s.handoff_codes || []).join(','),
    s.messages || 0,
    s.recent ? ctx.recentsText(s.recent) : null,
    matchUi ? [
      matchUi.level,
      matchUi.origin?.agora,
      matchUi.last_activity?.source,
      matchUi.last_activity?.at ? ago(matchUi.last_activity.at) : null,
      openThreads(matchUi).map((f) => `${f.id}:${f.subject}`).join(','),
      e ? `${e.mode}:${endText(e)}` : null,
    ] : null,
    stripKeyOf(ctx.getStripSheet()),
  ]);
}

/**
 * @param {OverviewThread} t
 * @param {OverviewWindow} w
 * @param {PanelsCtx} ctx
 * @returns {string}
 */
export function threadSheetSig(t, w, ctx) {
  const byCode = new Map((w.sessions || []).map((s) => [s.code, s]));
  return threadsPanelSig('thread', [
    currentAppLanguage(),
    ctx.periodLabel(),
    t.id,
    t.subject,
    t.state,
    t.sharing ? `${t.sharing.visibility}:${teamLabel(t.sharing)}` : null,
    t.next_wakeup ? `${t.next_wakeup.at}:${wakeupTip(t.next_wakeup)}` : null,
    ago(t.last_activity_at),
    t.messages,
    t.messages_total,
    t.recent ? ctx.recentsText(t.recent) : null,
    (t.humans || []).map((x) => [x.handle, x.name, x.messages, x.recent]),
    (t.sessions || []).map((x) => {
      const s = byCode.get(x.code);
      return [x.code, x.messages, x.recent, s ? doSessionName(s) : null, s ? sessionState(s) : null, s ? agentColor(s) : null];
    }),
    (t.external || []).map((x) => [who(x), x.messages]),
    (t.last3 || []).map((m) => [m.author_code, m.author_name, m.created_at, m.summary, m.excerpt]),
  ]);
}

/**
 * @param {OverviewThread[]} threadList
 * @param {OverviewWindow} w
 * @param {PanelsCtx} ctx
 * @returns {string}
 */
export function threadsListRenderSig(threadList, w, ctx) {
  const byCode = new Map((w.sessions || []).map((x) => [x.code, x]));
  const sessName = (/** @type {{ code: string }} */ x) => { const s2 = byCode.get(x.code); return s2 ? doSessionName(s2) : x.code; };
  return threadsPanelSig('list', [
    currentAppLanguage(),
    ctx.periodLabel(),
    threadList.map((t) => [
      t.id,
      t.subject,
      t.state,
      ctx.threadLiveliness(t, w),
      ago(t.last_activity_at),
      t.sharing ? `${t.sharing.visibility}:${teamLabel(t.sharing)}` : null,
      t.next_wakeup ? t.next_wakeup.at : null,
      t.recent ? ctx.recentsText(t.recent) : null,
      t.messages,
      t.messages_total,
      (t.humans || []).map((x) => `${ctx.humLabel(x)}:${x.messages}`),
      (t.sessions || []).map((x) => `${sessName(x)}:${x.messages}`),
      (t.external || []).map((x) => `${who(x)}:${x.messages}`),
    ]),
  ]);
}
