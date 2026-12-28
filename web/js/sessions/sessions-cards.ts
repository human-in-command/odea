import type { SessionRow, ViewContext } from './sessions-shared.ts';

import { tn, tp } from '../i18n/i18n-pure.js';
import { ago, modelBadge, h, doSessionName, svgIcon, viewText } from '../core/core.ts';
import { formatAgentAddress } from '../participants/agent-address-pure.ts';
import { threadAAddStrip, terminateStrip, menuButton, endEffect, openThreadWith } from './session-actions.ts';
import { blockedText } from '../core/core-pure.ts';
import { sessionAnswerLine } from './session-answer-pure.ts';
import { activityOf, activitySession } from '../activity/activity.ts';
import { duration, kTokens, shortTool, stateText, tokensPerHourText, tokensTitle,
  totalTokensPerHour } from '../activity/activity-pure.ts';
import { flattenByThread, cleanButton, shownState, selectionEffect, groupByRepo, groupByThread,
  limitTo, sessionUsageText, sessionUsageTitle } from './sessions-pure.ts';
import { CAUSE, V2_STATE, allSlot, contextMarker, dotted, gauges, nameTitle, repo, ring,
  sessionSlot, tags, waitingLine } from './sessions-shared.ts';

export type Filed = { s: SessionRow, raison: string };

export type Rank = { travail: SessionRow[], veille: SessionRow[], nettoyer: Filed[] };

export type CardParts = { under: unknown[], figure?: HTMLElement | null, state?: HTMLElement | null, end?: HTMLElement | null };

const ICONS: Record<string, string> = {
  nettoyer: 'M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13',
  travail: 'M3 12h4l3-7 4 14 3-7h4',
  veille: 'M12 3a9 9 0 1 0 9 9 7 7 0 0 1-9-9z',
};

function icon(name: string) {
  return svgIcon(ICONS[name], { viewBox: '0 0 24 24', className: 'ss-ic-svg' });
}

export function createSessionCards(ctx: ViewContext): { columns: (rank: Rank) => HTMLElement } {
  return { columns: (rank) => columns(ctx, rank) };
}

function columns(ctx: ViewContext, rank: Rank): HTMLElement {
  const total = kTokens(totalTokensPerHour(rank.travail.map((s) => activitySession(s.id)).filter((x) => x != null)));
  const of: Record<string, () => HTMLElement> = {
    travail: () => column(ctx, 'travail', tp('ss.col_work'), [String(rank.travail.length), total ? `${total} tokens / h` : null]
      .filter(Boolean).join(' · '), tp('ss.stat_working_tip'), rank.travail, () => workBody(ctx, rank.travail)),
    veille: () => column(ctx, 'veille', tp('ss.col_idle'), String(rank.veille.length), tp('ss.col_idle_sub'),
      rank.veille, () => eveBody(ctx, rank.veille), h('div', { class: 'ss-col-actions' }, ctx.getSilentOnes().button)),
    nettoyer: () => column(ctx, 'nettoyer', tp('ss.col_end'), String(rank.nettoyer.length), tp('ss.col_end_sub'),
      rank.nettoyer.map((x) => x.s), () => cleanBody(ctx, rank.nettoyer), batchEnd(ctx, rank.nettoyer.map((x) => x.s))),
  };
  const oneColumn = ctx.getOneColumn();
  if (oneColumn) return h('div', { class: 'ss-cols is-one' }, of[oneColumn]());
  return h('div', { class: 'ss-cols' }, Object.values(of).map((f) => f()));
}

function column(ctx: ViewContext, id: string, title: string, n: string, tip: string, sessions: SessionRow[], body: () => HTMLElement, actionsList?: HTMLElement | null): HTMLElement {
  const { box } = allSlot(sessions, tp('ss.select_group', { titre: title }), ctx);
  return h('section', { class: `ss-col surface ${id}${sessions.length === 0 ? ' is-empty' : ''}`, 'aria-label': title },
    h('div', { class: 'ss-col-h', title: tip }, box, h('span', { class: 'ss-ic' }, icon(id)), h('h2', { text: title }),
      h('span', { class: 'ss-col-n', text: n }), sessions.length ? actionsList || null : null),
    sessions.length ? body() : h('div', { class: 'ss-empty', text: id === 'nettoyer' ? tp('ss.empty_end')
      : id === 'travail' ? tp('ss.empty_work') : tp('ss.empty_idle') }));
}

function limited<T>(ctx: ViewContext, items: T[], id: string): { visibles: T[], reste: number } {
  return limitTo(items, ctx.columnMax(), !!ctx.getOneColumn() || ctx.expanded.has(id));
}

function othersMore(ctx: ViewContext, id: string, remainder: number): HTMLElement | null {
  if (ctx.getOneColumn()) return null;
  if (ctx.expanded.has(id)) {
    return h('button', { class: 'ss-more', type: 'button', text: tp('ss.collapse'), onclick: () => { ctx.expanded.delete(id); ctx.render(); } });
  }
  return remainder ? h('button', { class: 'ss-more', type: 'button', text: tn('ss.plus_more', remainder),
    onclick: () => { ctx.expanded.add(id); ctx.render(); } }) : null;
}

function cleanBody(ctx: ViewContext, items: Filed[]): HTMLElement {
  const { visibles: visible, reste: remainder } = limited(ctx, items, 'nettoyer');
  return h('div', { class: 'ss-col-l' },
    visible.map(({ s, raison: cause }) => card(ctx, s, {
      under: [h('b', { class: cause === 'injoignable' ? 'ss-cause w' : 'ss-cause', text: CAUSE[cause] }),
        formatAgentAddress(s, { includeMachine: ctx.getManyMachines(), includeId: false })
          || (ctx.getManyMachines() ? s.machine || tp('ss.no_host') : null),
        cause === 'injoignable' ? blockedText(s) || viewText(s) : null],
      end: oneEnd(ctx, s),
    })),
    othersMore(ctx, 'nettoyer', remainder));
}

function workBody(ctx: ViewContext, sessions: SessionRow[]): HTMLElement {
  const setView = ctx.getSetView();
  const flat: Array<{ s: SessionRow, fil: { id: number, subject?: string | null } | null }> = flattenByThread(groupByThread(sessions, setView && setView.window ? setView.window.threads : null));
  if (ctx.getSortBy() === 'contexte') flat.sort((a, b) => sessions.indexOf(a.s) - sessions.indexOf(b.s));
  return h('div', { class: 'ss-col-l' }, flat.map(({ s, fil: thread }) => {
    const a = activitySession(s.id);
    const tokens = a ? tokensPerHourText(a) : null;
    return card(ctx, s, {
      figure: tokens && tokens !== '—' ? h('span', { class: 'ss-tokens', title: tokensTitle(a), text: tokens }) : null,
      under: [repo(s),
        thread ? h('a', { href: `/threads/${thread.id}`, title: `#${thread.id} ${thread.subject}`, text: thread.subject || tp('ss.thread_n', { id: thread.id }) }) : null,
        formatAgentAddress(s, { includeMachine: ctx.getManyMachines(), includeId: false })
          || shortTool(s.tool || s.agent_type || (a && a.tool))],
      state: workState(s),
    });
  }));
}

function workState(s: SessionRow): HTMLElement {
  const l = activityOf(s.id);
  if (l) {
    const next = [l.detail, l.sinceS != null ? tp('ss.for_dur', { d: duration(l.sinceS) }) : null].filter(Boolean);
    return h('div', { class: 'ss-act-e', title: stateText(l) },
      h('i', { class: `act-p ${l.state}`, 'aria-hidden': 'true' }), h('b', { text: l.label }),
      next.length ? ` · ${next.join(' · ')}` : null);
  }
  const e = shownState(s);
  const act = s.last_activity || { at: null, source: null };
  return h('div', { class: 'ss-act-e inconnue', title: tp('ss.state_agora_tip') },
    h('i', { class: 'act-p', 'aria-hidden': 'true' }),
    e === 'tour' || e === 'occupee' || e === 'passation' ? V2_STATE[e] : tp('ss.active_ago', { ago: act.at ? ago(act.at) : '—' }));
}

function eveBody(ctx: ViewContext, sessions: SessionRow[]): HTMLElement {
  const byContext = ctx.getSortBy() === 'contexte';
  const flat: Array<{ depot: string | null, s: SessionRow }> = byContext ? sessions.map((s) => ({ depot: null, s }))
    : groupByRepo(sessions).flatMap((g) => g.sessions.map((s) => ({ depot: g.depot, s })));
  const { visibles: visible, reste: remainder } = limited(ctx, flat, 'veille');
  const out: unknown[] = [];
  let current: string | null | undefined;
  for (const { depot: d, s } of visible) {
    if (!byContext && d !== current) { out.push(h('div', { class: 'ss-repo-t', text: d || tp('ss.no_repo') })); current = d; }
    const act = s.last_activity || { at: null, source: null };
    out.push(card(ctx, s, { under: [byContext ? repo(s) : null,
      formatAgentAddress(s, { includeMachine: ctx.getManyMachines(), includeId: false })
        || (ctx.getManyMachines() ? s.machine : null),
      act.at ? ago(act.at) : '—'] }));
  }
  return h('div', { class: 'ss-col-l' }, out, othersMore(ctx, 'veille', remainder));
}

function card(ctx: ViewContext, s: SessionRow, { under, figure = null, state = null, end = null }: CardParts): HTMLElement {
  const usageText = sessionUsageText(s);
  const usage = usageText ? h('span', { class: 'ss-tokens ss-usage', title: sessionUsageTitle(s), text: usageText }) : null;
  return h('div', { class: `ss-s st-${shownState(s)}` + (ctx.selected.has(s.id) ? ' sel' : '') + (ctx.checkable(s) ? '' : ' fige'),
    dataset: { id: String(s.id) } },
  sessionSlot(s, ctx),
  ring(s),
  h('div', { class: 'ss-s-t' },
    h('div', { class: 'ss-s-h' }, h('b', { class: 'ss-name', title: nameTitle(s) }, doSessionName(s), contextMarker(s)), figure || usage),
    h('small', {}, dotted(under))),
  menuButton(doSessionName(s), () => ctx.actionsList(s)),
  h('div', { class: 'ss-s-b' },
    state,
    sessionAnswerLine(s.answer) ? h('div', { class: 'ss-blocked', text: sessionAnswerLine(s.answer) }) : null,
    waitingLine(s),
    tags(s, true, ctx.endRequested),
    h('div', { class: 'ss-meta' }, gauges(s)),
    h('div', { class: 'ss-foot' }, quickActions(ctx, s), modelBadge(s.model, s.effort, s), end)));
}

function quickActions(ctx: ViewContext, s: SessionRow): HTMLElement | null {
  if (!s || s.ended_at || shownState(s) === 'injoignable') return null;
  return h('div', { class: 'ss-actions-quick' },
    h('button', {
      type: 'button', class: 'ss-action-link',
      text: tp('ss.quick_new_thread'),
      title: tp('ss.quick_new_tip', { nom: doSessionName(s) }),
      onclick: () => openThreadWith(s),
    }),
    h('button', {
      type: 'button', class: 'ss-action-link',
      text: tp('ss.quick_add_thread'),
      title: tp('ss.quick_add_tip', { nom: doSessionName(s) }),
      onclick: () => ctx.openStrip(threadAAddStrip(s, { fermer: ctx.closeStrip, apres: ctx.reread })),
    }));
}

function batchEnd(ctx: ViewContext, sessions: SessionRow[]): HTMLElement | null {
  if (!sessions.length) return null;
  const b = cleanButton(sessions.map((s) => endEffect(s).mode));
  return h('div', { class: 'ss-col-actions ss-end-batch' },
    h('button', { class: 'btn danger ss-end-batch-b', type: 'button', text: b.libelle,
      disabled: !!ctx.getStripEl() || b.desactive,
      title: b.desactive ? tp('ss.group_none_endable') : null,
      onclick: () => ctx.openStrip(terminateStrip(sessions, { fermer: ctx.closeStrip, apres: ctx.afterEnd,
        complement: selectionEffect(sessions.map((s) => endEffect(s).mode)) + '.' })) }));
}

function oneEnd(ctx: ViewContext, s: SessionRow): HTMLElement | null {
  if (!endEffect(s).actif || ctx.endRequested(s)) return null;
  return h('button', { class: 'btn danger ss-end-one', type: 'button', text: tp('ss.end_btn'),
    'aria-label': tp('ss.end_aria', { nom: doSessionName(s) }), disabled: !!ctx.getStripEl(),
    onclick: () => ctx.openStrip(terminateStrip([s], { fermer: ctx.closeStrip, apres: ctx.afterEnd })) });
}
