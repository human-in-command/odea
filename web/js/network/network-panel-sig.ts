import { sessionBook } from '../sessions/session-relays-pure.ts';
import { currentAppLanguage } from '../i18n/i18n-pure.ts';
import { ago, doSessionName, sessionState, textPresence } from '../core/core.ts';
import { blockedText } from '../core/core-pure.ts';
import { measuresText } from '../participants/participants.ts';
import { sessionAnswerLine } from '../sessions/session-answer-pure.ts';
import { endEffect, endText, openThreads } from '../sessions/session-actions.ts';
import { hibernatedBadge, showsHibernatedBadge } from '../sessions/warm-hibernate-pure.ts';
import { showsHandingOverBadge } from '../sessions/handoff-pure.ts';
import { teamLabel, who } from '../threads/share-pure.ts';
import { wakeupTip } from '../wakeups/wakeups-display-pure.ts';
import { agentColor } from './network-palette.ts';
import { sessionsPanelSig, sharingDockSig, threadsPanelSig } from './network-panel-diff-pure.ts';
import type { OverviewSession, OverviewThread, OverviewWindow, PanelsCtx, StripSheet } from '../../../tests/front/types/network-panels.ts';

const stripElIds = new WeakMap<object, number>();
let stripElSeq = 0;

function stripKeyOf(strip: StripSheet | null) {
  if (!strip) return null;
  let id = stripElIds.get(strip.el);
  if (!id) {
    id = ++stripElSeq;
    stripElIds.set(strip.el, id);
  }
  return `${strip.sid}:${id}`;
}

export function dockRenderSig(p: {
  active: boolean;
  open: boolean;
  tab: string;
  layers: unknown;
  threads: Array<{ id: number; subject: string; visibility?: string | null; teamLabel?: string | null }>;
}): string {
  return sharingDockSig({ ...p, lang: currentAppLanguage() });
}

function sessionRowSig(s: OverviewSession, ctx: PanelsCtx) {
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

export function sessionsListRenderSig(
  p: {
    period: string;
    subText: string;
    max: number;
    hidden: number;
    endedShown: boolean;
    humans: NonNullable<OverviewWindow['humans']>;
    sessions: OverviewSession[];
  },
  ctx: PanelsCtx,
): string {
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

export function sessionSheetSig(s: OverviewSession, ctx: PanelsCtx): string {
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
    s.is_mine,
    s.cache_lifetime ? `${s.cache_lifetime.origin}:${s.cache_lifetime.lifetime?.minutes ?? ''}:${s.cache_lifetime.lifetime?.precision ?? ''}:${s.cache_lifetime.requested?.minutes ?? ''}` : null,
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

export function threadSheetSig(t: OverviewThread, w: OverviewWindow, ctx: PanelsCtx): string {
  const book = sessionBook(w.sessions || []);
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
      const s = book.find(x.session_id, x.code);
      return [x.code, x.messages, x.recent, s ? doSessionName(s) : null, s ? sessionState(s) : null, s ? agentColor(s) : null];
    }),
    (t.external || []).map((x) => [who(x), x.messages]),
    (t.last3 || []).map((m) => [m.author_code, m.author_name, m.created_at, m.summary, m.excerpt]),
  ]);
}

export function threadsListRenderSig(threadList: OverviewThread[], w: OverviewWindow, ctx: PanelsCtx): string {
  const book = sessionBook(w.sessions || []);
  const sessName = (x: { code: string; session_id?: number }) => { const s2 = book.find(x.session_id, x.code); return s2 ? doSessionName(s2) : x.code; };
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
