import type { SessionLine } from './session-row-pure.ts';
import { compareText } from '../core/formats-pure.ts';
import { isHibernatedSession } from './warm-hibernate-pure.ts';
import { contextPercent } from './sessions-gauges-pure.ts';
import { sessionEstimatedCost, usageCostText } from './sessions-usage-pure.ts';

export type BoardView = 'project' | 'machine';
export type BoardSort = 'activity' | 'context' | 'cost';
export type BoardOrder = { rows: string[], ids: number[] };
export type BoardRow = { key: string, sessions: SessionLine[] };

export const BOARD_SORTS: readonly BoardSort[] = ['activity', 'context', 'cost'];

const MAIN_COLUMNS = ['busy', 'listening', 'hibernated'];
const OTHER_COLUMNS = ['will_not_answer', 'unreachable', 'inactive', 'interface', 'no_session', 'ended'];

export function boardSessions<T extends SessionLine>(sessions: T[] | null | undefined): T[] {
  return (sessions || []).filter((s) => isHibernatedSession(s) || !s.ended_at);
}

export function columnOf(s: SessionLine): string { return s.state || ''; }

export function groupByColumn<T extends SessionLine>(sessions: T[]): Map<string, T[]> {
  const byCol: Map<string, T[]> = new Map();
  for (const s of sessions) {
    const col = columnOf(s);
    let list = byCol.get(col);
    if (!list) {
      list = [];
      byCol.set(col, list);
    }
    list.push(s);
  }
  return byCol;
}

export function boardColumns(sessions: SessionLine[]): string[] {
  const present = new Set(sessions.map(columnOf));
  const rank = (c: string) => (OTHER_COLUMNS.includes(c) ? OTHER_COLUMNS.indexOf(c) : OTHER_COLUMNS.length);
  return [...MAIN_COLUMNS, ...[...present].filter((c) => !MAIN_COLUMNS.includes(c)).sort((a, b) => rank(a) - rank(b))];
}

export function rowKey(s: SessionLine, view: BoardView): string {
  if (view === 'machine') return s.machine || '';
  return s.repo && s.repo !== 'aucun' && s.repo !== '?' ? s.repo : '';
}

function sortValue(s: SessionLine, sort: BoardSort): number | null {
  if (sort === 'context') return isHibernatedSession(s) ? null : contextPercent(s);
  if (sort === 'cost') return sessionEstimatedCost(s);
  const at = Date.parse(String((s.last_activity && s.last_activity.at) || s.last_seen_at || s.started_at || ''));
  return Number.isFinite(at) ? at : null;
}

function compareSessions(a: SessionLine, b: SessionLine, sort: BoardSort): number {
  const va = sortValue(a, sort);
  const vb = sortValue(b, sort);
  if (va == null || vb == null) return Number(va == null) - Number(vb == null) || a.id - b.id;
  return vb - va || a.id - b.id;
}

export function orderBoard(previous: BoardOrder | null, sessions: SessionLine[], view: BoardView, sort: BoardSort): BoardOrder {
  const counts: Map<string, number> = new Map();
  for (const s of sessions) counts.set(rowKey(s, view), (counts.get(rowKey(s, view)) || 0) + 1);
  const rows = previous ? [...previous.rows] : [];
  const ids = previous ? [...previous.ids] : [];
  const knownRows = new Set(rows);
  const knownIds = new Set(ids);
  rows.push(...[...counts.keys()].filter((key) => !knownRows.has(key)).sort((a, b) => Number(a === '') - Number(b === '')
    || (counts.get(b) || 0) - (counts.get(a) || 0) || compareText(a, b)));
  ids.push(...sessions.filter((s) => !knownIds.has(s.id)).sort((a, b) => compareSessions(a, b, sort)).map((s) => s.id));
  return { rows, ids };
}

export function boardRows(order: BoardOrder, sessions: SessionLine[], view: BoardView): BoardRow[] {
  const byId: Map<number, SessionLine> = new Map(sessions.map((s) => [s.id, s]));
  const ordered = order.ids.flatMap((id) => {
    const s = byId.get(id);
    return s ? [s] : [];
  });
  return order.rows.map((key) => ({ key, sessions: ordered.filter((s) => rowKey(s, view) === key) }));
}

export function chipValue(s: SessionLine, sort: BoardSort, restText: string | null): string {
  if (sort === 'context') {
    const p = isHibernatedSession(s) ? null : contextPercent(s);
    return p == null ? '' : `${p} %`;
  }
  if (sort === 'cost') return usageCostText(sessionEstimatedCost(s)) || '';
  return isHibernatedSession(s) && restText ? restText : '';
}

export function columnTracks(sessions: SessionLine[], columns: string[], nameOf: (s: SessionLine) => string): string[] {
  return columns.map((column) => {
    const lengths = sessions.filter((s) => columnOf(s) === column).map((s) => nameOf(s).length);
    const longest = Math.min(34, Math.max(12, ...lengths));
    const weight = Math.max(1, lengths.reduce((sum, n) => sum + n, 0));
    return `minmax(min(${longest + 8}ch, calc((100% - var(--sb-axis-w)) * ${(0.9 / columns.length).toFixed(3)})), ${weight}fr)`;
  });
}

export function parseSort(stored: string | null): BoardSort {
  const wanted = stored === 'contexte' ? 'context' : stored;
  return BOARD_SORTS.find((s) => s === wanted) || 'activity';
}

export function parseView(stored: string | null): BoardView {
  return stored === 'machine' ? 'machine' : 'project';
}
