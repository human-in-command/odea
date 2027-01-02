import type { SessionRow, BoardContext } from './sessions-shared.ts';
import type { MenuItem } from './session-actions-pure.ts';
import type { BoardView } from './sessions-board-pure.ts';

import { tn, tp } from '../i18n/i18n-pure.ts';
import { h, modelBadge, doSessionName, textPresence, toolName } from '../core/core.ts';
import { blockedText } from '../core/core-pure.ts';
import { canEndEffect, endEffect, sessionItems } from './session-actions.ts';
import { handoffBatch } from './handoff-pure.ts';
import { sessionAnswerLine } from './session-answer-pure.ts';
import { hibernatedContextView, isHibernatedSession } from './warm-hibernate-pure.ts';
import { contextText, selectionEffect, sessionUsageText, sessionUsageTitle } from './sessions-pure.ts';
import { columnOf, rowKey } from './sessions-board-pure.ts';
import { columnLabel, counts, glyph, rowTitle } from './sessions-board.ts';
import { linksThreads, repo, tags } from './sessions-shared.ts';
import { originSign } from '../structures/structure-sign.ts';

export type DetailGestures = {
  close: () => void;
  deselect: () => void;
  relayBatch: (lines: SessionRow[]) => void;
  end: (lines: SessionRow[]) => void;
  items: (s: SessionRow) => Parameters<typeof sessionItems>[1];
};

export function summaryPanel(sessions: SessionRow[], columns: string[], view: BoardView): HTMLElement {
  const other: BoardView = view === 'machine' ? 'project' : 'machine';
  const byKey: Map<string, SessionRow[]> = new Map();
  for (const s of sessions) {
    const key = rowKey(s, other);
    byKey.set(key, [...(byKey.get(key) || []), s]);
  }
  const rows = [...byKey.entries()].sort(([, a], [, b]) => b.length - a.length);
  return h('div', { class: 'sb-summary' },
    h('h2', { text: other === 'machine' ? tp('nav.postes') : tp('nav.depots') }),
    rows.map(([key, lines]) => h('div', { class: 'sb-sum-row' },
      h('b', { text: rowTitle(key, other) }),
      counts(lines, columns).map(({ column, n }) => h('span', { title: columnLabel(column) }, glyph(column), String(n))))));
}

export function selectionPanel(lines: SessionRow[], busy: boolean, gestures: DetailGestures): HTMLElement {
  const { libelle, titre, desactive } = handoffBatch(lines);
  const terminable = lines.filter((s) => canEndEffect(endEffect(s))).length;
  return h('div', { class: 'ss-selbar sb-selection', role: 'region', 'aria-label': tp('ss.selection_aria') },
    h('b', { text: tn('ss.n_selected', lines.length) }),
    h('p', { class: 'ss-recap', text: tp('ss.end_colon', { long: selectionEffect(lines.map((s) => endEffect(s).mode)) }) }),
    h('button', { class: 'btn', type: 'button', dataset: { fb: 'deselect' }, text: tp('ss.deselect_all'), onclick: gestures.deselect }),
    h('button', { class: 'btn ss-handoff-batch', type: 'button', text: libelle, title: titre,
      disabled: busy || desactive, onclick: () => gestures.relayBatch(lines) }),
    h('button', { class: 'btn danger ss-terminate', type: 'button', text: tp('ss.end_selection'),
      disabled: busy || !terminable, title: terminable ? null : tp('ss.sel_none_endable'),
      onclick: () => gestures.end(lines) }));
}

function fact(label: string, value: unknown, title?: string | null): HTMLElement | null {
  return value ? h('div', { class: 'sb-fact' }, h('dt', { text: label }), h('dd', { title: title || null }, value)) : null;
}

function actions(s: SessionRow, gestures: DetailGestures): HTMLElement {
  const items = sessionItems(s, { ...gestures.items(s), noThreadPlace: true })
    .filter((x): x is MenuItem => x !== '-');
  return h('div', { class: 'sb-actions' }, items.map(({ label, aide, desactive, danger, action }) => [
    h('button', { class: `btn small${danger ? ' danger' : ''}`, type: 'button', text: label, title: aide || null,
      disabled: desactive, dataset: { fb: `act-${label}` }, onclick: () => action?.() }),
    danger && desactive ? h('small', { class: 'sb-cause', text: aide }) : null,
  ]));
}

export function sessionPanel(ctx: BoardContext, s: SessionRow, gestures: DetailGestures): HTMLElement {
  const asleep = isHibernatedSession(s);
  const column = columnOf(s);
  const usage = sessionUsageText(s);
  const { texte } = hibernatedContextView();
  return h('div', { class: 'sb-detail', role: 'region', 'aria-label': doSessionName(s), dataset: { id: String(s.id) } },
    h('div', { class: 'sb-detail-h' }, h('h2', {}, doSessionName(s), originSign(s)),
      h('button', { class: 'sb-close', type: 'button', dataset: { fb: 'close' }, 'aria-label': tp('common.close'),
        title: tp('common.close'), text: '×', onclick: gestures.close })),
    h('p', { class: 'sb-state' }, glyph(column), columnLabel(column)),
    [blockedText(s), sessionAnswerLine(s.answer)].map((t) => (t ? h('p', { class: 'ss-blocked', text: t }) : null)),
    textPresence(s) ? h('p', { class: 'sb-presence', text: textPresence(s) }) : null,
    tags(s, false, ctx.endRequested),
    h('dl', {},
      fact(tp('sb.on'), linksThreads((s.threads && s.threads.open || []).filter((f) => f.participating), 4)),
      fact(tp('usage.repo'), repo(s)),
      fact(tp('ss.machine'), s.machine),
      fact(tp('ss.tool'), toolName(s.tool || s.agent_type)),
      fact(tp('usage.model'), modelBadge(s.model, s.effort, s)),
      fact(tp('ss.gauge_ctx'), asleep ? texte : contextText(s.metrics)),
      fact(tp('sb.usage_24h'), usage, sessionUsageTitle(s))),
    actions(s, gestures));
}
