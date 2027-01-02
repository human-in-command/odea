import type { SessionRow, BoardContext } from './sessions-shared.ts';
import type { BoardRow, BoardSort, BoardView } from './sessions-board-pure.ts';

import { tn, tp } from '../i18n/i18n-pure.ts';
import { ageS, h, doSessionName } from '../core/core.ts';
import { duration } from '../activity/activity-pure.ts';
import { openThreads } from './session-actions.ts';
import type { IndexedOverviewThread } from './sessions-pure.ts';
import { indexOverviewThreads, resolveSessionThread, sessionUsageTitle } from './sessions-pure.ts';
import { isHibernatedSession } from './warm-hibernate-pure.ts';
import { chipValue, columnOf, columnTracks, groupByColumn } from './sessions-board-pure.ts';
import { allSlot, contextMarker, repo, sessionSlot } from './sessions-shared.ts';
import { originSign } from '../structures/structure-sign.ts';

export type BoardInput = {
  rows: BoardRow[];
  columns: string[];
  sessions: SessionRow[];
  view: BoardView;
  sort: BoardSort;
  focused: number | null;
  searching: boolean;
  linkedRow: string | null;
};

export type BoardGestures = {
  focus: (id: number) => void;
  thread: (s: SessionRow) => void;
  end: (s: SessionRow) => void;
};

export function columnLabel(column: string): string {
  switch (column) {
    case 'busy': return tp('sb.col_busy');
    case 'listening': return tp('sb.col_listening');
    case 'hibernated': return tp('wh.badge');
    case 'will_not_answer': return tp('core.st_sans_reponse');
    case 'unreachable': return tp('core.st_injoignable');
    case 'ended': return tp('ss.fin_ended');
    case 'inactive': return tp('sb.col_inactive');
    default: return tp('sb.col_other');
  }
}

export function glyph(column: string): HTMLElement {
  return h('i', { class: `sb-g ${column}`, role: 'img', 'aria-label': columnLabel(column) });
}

export function restText(s: SessionRow): string | null {
  const age = ageS(s.last_seen_at);
  return age == null ? null : duration(age);
}

export function subjectOf(ctx: BoardContext, s: SessionRow, threadIndex?: Map<number, IndexedOverviewThread>): string {
  const index = threadIndex || indexOverviewThreads(ctx.getSetView()?.window?.threads);
  const thread = resolveSessionThread(s, index);
  if (!thread) return tp('ss.no_open_thread');
  return thread.subject || tp('ss.thread_n', { id: thread.id });
}

export function rowTitle(key: string, view: BoardView): string {
  if (key) return key;
  return view === 'machine' ? tp('ss.no_host') : tp('ss.no_repo');
}

function chip(ctx: BoardContext, input: BoardInput, gestures: BoardGestures, s: SessionRow,
  threadIndex: Map<number, IndexedOverviewThread>): HTMLElement {
  const value = chipValue(s, input.sort, restText(s));
  const column = columnOf(s);
  const marked = ctx.selected.has(s.id) || input.focused === s.id;
  const name = doSessionName(s);
  const asleepWithoutThread = isHibernatedSession(s) && !openThreads(s).length;
  return h('div', { class: `sb-chip${marked ? ' sel' : ''}`, dataset: { id: String(s.id) } },
    h('span', { class: 'sb-mark' }, glyph(column), sessionSlot(s, ctx)),
    h('button', { class: 'sb-name', type: 'button', dataset: { fb: `s${s.id}` }, onclick: () => gestures.focus(s.id) },
      h('span', { class: 'sb-name-t' }, name, contextMarker(s), originSign(s, false)),
      h('span', { class: 'sb-subject', text: subjectOf(ctx, s, threadIndex) }),
      input.searching ? h('span', { class: 'sb-where', text: [repo(s), s.machine].filter(Boolean).join(' · ') }) : null),
    ctx.endRequested(s) ? h('span', { class: 'sb-flag', text: tp('ss.tag_end_req_short') }) : null,
    asleepWithoutThread ? h('span', { class: 'sb-flag', text: tp('sb.no_thread_short') }) : null,
    value ? h('small', { class: 'sb-value', title: input.sort === 'cost' ? sessionUsageTitle(s) : null, text: value }) : null,
    input.searching ? h('div', { class: 'sb-quick' },
      h('button', { class: 'btn small', type: 'button', text: tp('sb.quick_thread'), onclick: () => gestures.thread(s) }),
      h('button', { class: 'btn small', type: 'button', text: tp('sb.quick_detail'), onclick: () => gestures.focus(s.id) }),
      h('button', { class: 'btn small danger', type: 'button', text: tp('ss.end_btn') + '…', disabled: !ctx.checkable(s),
        onclick: () => gestures.end(s) })) : null);
}

export function counts(sessions: SessionRow[], columns: string[]): Array<{ column: string, n: number }> {
  return columns.map((column) => ({ column, n: sessions.filter((s) => columnOf(s) === column).length }));
}

export function board(ctx: BoardContext, input: BoardInput, gestures: BoardGestures): HTMLElement {
  const tracks = columnTracks(input.sessions, input.columns, (s) => doSessionName(s));
  const template = `--sb-tracks:${tracks.join(' ')}`;
  const axis = input.view === 'machine' ? tp('ss.machine') : tp('usage.repo');
  const setView = ctx.getSetView();
  const threadIndex = indexOverviewThreads(setView && setView.window ? setView.window.threads : null);
  const allByCol = groupByColumn(input.sessions);
  const head = h('div', { class: 'sb-row sb-head', style: template },
    h('div', { class: 'sb-axis', text: axis }),
    input.columns.map((column) => {
      const all = allByCol.get(column) || [];
      const label = columnLabel(column);
      return h('div', { class: 'sb-col-h' }, allSlot(all, tp('sb.select_group', { name: label }), ctx).box,
        glyph(column), h('b', { text: label }), h('span', { class: 'sb-n', text: String(all.length) }));
    }));
  const rows = input.rows.filter((row) => !input.searching || row.sessions.length).map((row) => {
    const title = rowTitle(row.key, input.view);
    const rowByCol = groupByColumn(row.sessions);
    return h('div', { class: `sb-row${input.linkedRow === row.key ? ' is-linked' : ''}`, style: template, dataset: { row: row.key } },
      h('div', { class: 'sb-row-h' }, allSlot(row.sessions, tp('sb.select_group', { name: title }), ctx).box,
        h('b', { text: title }), h('span', { class: 'sb-n', text: String(row.sessions.length) }),
        h('span', { class: 'sb-row-counts' }, input.columns.map((column) => ({ column, n: (rowByCol.get(column) || []).length }))
          .filter((c) => c.n)
          .map(({ column, n }) => h('span', {}, glyph(column), String(n))))),
      input.columns.map((column) => h('div', { class: 'sb-cell' },
        (rowByCol.get(column) || []).map((s) => chip(ctx, input, gestures, s, threadIndex)))));
  });
  return h('div', { class: 'sb-table', role: 'group', 'aria-label': tp('nav.sessions') }, head, rows,
    input.searching ? h('p', { class: 'sb-found', text: tn('ss.n_sessions', input.sessions.length) }) : null);
}

export function createTip(ctx: BoardContext, find: (id: number) => SessionRow | undefined): { el: HTMLElement, watch: (root: HTMLElement) => void } {
  const el: HTMLElement = h('div', { class: 'sb-tip', role: 'tooltip', hidden: true });
  const hide = () => { el.hidden = true; };
  const show = (event: Event) => {
    const target = event.target as HTMLElement;
    if (event.type === 'focusin' && target.matches?.(':focus-visible') === false) return;
    const chipEl = target.closest?.('.sb-chip') as HTMLElement | null;
    const s = chipEl ? find(Number(chipEl.dataset.id)) : undefined;
    if (!chipEl || !s) { hide(); return; }
    el.replaceChildren(h('b', { text: doSessionName(s) }), h('p', { text: subjectOf(ctx, s) }),
      h('small', { text: [repo(s), s.machine].filter(Boolean).join(' · ') }));
    el.hidden = false;
    const at = chipEl.getBoundingClientRect();
    el.style.setProperty('left', `${Math.max(8, Math.min(at.left, window.innerWidth - el.offsetWidth - 8))}px`);
    const below = at.bottom + 6;
    el.style.setProperty('top', `${below + el.offsetHeight > window.innerHeight ? Math.max(8, at.top - el.offsetHeight - 6) : below}px`);
  };
  return {
    el,
    watch: (root) => {
      root.addEventListener('mouseover', show);
      root.addEventListener('focusin', show);
      root.addEventListener('mouseleave', hide);
      root.addEventListener('focusout', hide);
      addEventListener('scroll', hide, { passive: true });
    },
  };
}
