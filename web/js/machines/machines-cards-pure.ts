import { compareText } from '../core/formats-pure.ts';

export type LaunchProjectState = 'launchable' | 'to_approve' | 'excluded' | 'unavailable';
export type ScopeState = 'all' | 'some' | 'none';

export type CardHost = {
  launch_state?: ScopeState;
  launchable_projects?: number;
  counted_projects?: number;
  new_projects_state?: ScopeState;
  trusted_folders?: number;
  counted_folders?: number;
  repositories?: { launch_state?: LaunchProjectState }[] | null;
};

export type CardSession = {
  session_id?: number;
  role?: string | null;
  name?: string;
  repo?: string;
  atWork?: boolean;
  agent_type?: string | null;
  declaration?: { tool?: string | null } | null;
};

export type ActivityMark = { working: boolean, since: string | null };

export type SessionRow = { tool: string, title: string, project: string, working: boolean, since: string | null };
export type ProjectRow = { name: string | null, others: number, working: number, resting: number, tools: string[] };
export type Work = { sessions: SessionRow[], projects: ProjectRow[], total: number, working: number };

export type BarState = 'on' | 'new' | 'off';
export type Bar = { segments: { state: BarState, grow: number }[], joined: boolean };
export type Right = { bar: Bar, key: string, count: number | null, vars: Record<string, number>, known: boolean };

export const SESSION_ROWS = 3;
export const BAR_SEGMENTS = 12;
export const APPROVE_ALL_FROM = 4;
export const SEARCH_FROM = 8;
export const LINGER_ENABLE_COMMAND = 'loginctl enable-linger "$USER"';

export const lingerInactive = (host: { linger?: string | null } | null | undefined): boolean => !!host && host.linger === 'inactive';

const byText = (a: unknown, b: unknown): number => compareText(a, b, { sensitivity: 'base' });
const projectKey = (name: string | null | undefined): string => String(name || '').trim().toLowerCase().replaceAll('-', '_');
const projectName = (repo: string | undefined): string => (repo && repo !== 'aucun' ? repo : '');
const toolOf = (session: CardSession): string => (session.declaration && session.declaration.tool) || session.agent_type || '';

export function cardRank(health: string, decisions: number): number {
  if (health !== 'live') return 2;
  return decisions ? 0 : 1;
}

export function orderCards<T extends { health: string }>(cards: T[], decisionsOf: (card: T) => number): T[] {
  return [...cards].sort((a, b) => cardRank(a.health, decisionsOf(a)) - cardRank(b.health, decisionsOf(b)));
}

export function splitColumns<T>(cards: T[], weightOf: (card: T) => number): [T[], T[]] {
  const columns: [T[], T[]] = [[], []];
  const heights = [0, 0];
  for (const card of cards) {
    const at = heights[1] < heights[0] ? 1 : 0;
    columns[at].push(card);
    heights[at] += weightOf(card);
  }
  return columns;
}

export function cardWeight(workRows: number, decisions: number): number {
  return 200 + 41 * workRows + 48 * decisions;
}

const isWorking = (session: CardSession, marks: ReadonlyMap<number, ActivityMark> | null): boolean => {
  const mark = session.session_id != null && marks ? marks.get(session.session_id) : undefined;
  return mark ? mark.working : !!session.atWork;
};

function sessionRows(sessions: CardSession[], marks: ReadonlyMap<number, ActivityMark> | null): SessionRow[] {
  return [...sessions].sort((a, b) => (a.session_id || 0) - (b.session_id || 0)).map((session) => {
    const working = isWorking(session, marks);
    const mark = session.session_id != null && marks ? marks.get(session.session_id) : undefined;
    return { tool: toolOf(session), title: session.role || session.name || '', project: projectName(session.repo),
      working, since: working && mark ? mark.since : null };
  });
}

function addProject(into: ProjectRow, from: ProjectRow): void {
  into.working += from.working;
  into.resting += from.resting;
  into.tools = [...new Set([...into.tools, ...from.tools])];
}

function projectRowsOf(sessions: CardSession[], marks: ReadonlyMap<number, ActivityMark> | null): ProjectRow[] {
  const groups = new Map<string, ProjectRow>();
  for (const session of sessions) {
    const name = projectName(session.repo);
    const key = projectKey(name);
    const row = groups.get(key) || { name, others: 0, working: 0, resting: 0, tools: [] };
    const working = isWorking(session, marks);
    addProject(row, { name, others: 0, working: working ? 1 : 0, resting: working ? 0 : 1, tools: toolOf(session) ? [toolOf(session)] : [] });
    groups.set(key, row);
  }
  const sorted = [...groups.values()].sort((a, b) => (b.working + b.resting) - (a.working + a.resting) || byText(a.name, b.name));
  if (sorted.length <= SESSION_ROWS) return sorted;
  const rest: ProjectRow = { name: null, others: sorted.length - SESSION_ROWS + 1, working: 0, resting: 0, tools: [] };
  sorted.slice(SESSION_ROWS - 1).forEach((row) => addProject(rest, row));
  return [...sorted.slice(0, SESSION_ROWS - 1), rest];
}

export function workOf(sessions: CardSession[] | null | undefined, marks: ReadonlyMap<number, ActivityMark> | null): Work {
  const list = sessions || [];
  const grouped = list.length > SESSION_ROWS;
  return { sessions: grouped ? [] : sessionRows(list, marks), projects: grouped ? projectRowsOf(list, marks) : [],
    total: list.length, working: list.filter((session) => isWorking(session, marks)).length };
}

export function orderedTools(tools: string[], order: string[]): string[] {
  const rank = (tool: string) => (order.includes(tool) ? order.indexOf(tool) : order.length);
  return [...tools].sort((a, b) => rank(a) - rank(b) || byText(a, b));
}

export function barOf(on: number, waiting: number, total: number): Bar {
  if (total <= 0) return { segments: [{ state: 'off', grow: 1 }], joined: false };
  const shares: [BarState, number][] = [['on', on], ['new', waiting], ['off', Math.max(0, total - on - waiting)]];
  if (total > BAR_SEGMENTS) {
    return { segments: shares.filter(([, grow]) => grow > 0).map(([state, grow]) => ({ state, grow })), joined: true };
  }
  return { segments: shares.flatMap(([state, grow]) => Array.from({ length: grow }, () => ({ state, grow: 1 }))), joined: false };
}

const unknownRight = (key: string): Right => ({ bar: barOf(0, 0, 0), key, count: null, vars: {}, known: false });

export function launchRight(host: CardHost): Right {
  const state = host.launch_state;
  if (!state) return unknownRight('machines.card_launch_unknown');
  const launchable = host.launchable_projects || 0;
  const counted = host.counted_projects || 0;
  const waiting = (host.repositories || []).filter((repo) => repo.launch_state === 'to_approve').length;
  const bar = barOf(launchable, waiting, counted);
  if (!counted) return { bar, key: 'machines.card_launch_empty', count: null, vars: {}, known: true };
  if (state === 'all') return { bar, key: 'machines.card_launch_all', count: counted, vars: {}, known: true };
  if (state === 'none') return { bar, key: 'machines.card_launch_none', count: counted, vars: {}, known: true };
  return { bar, key: 'machines.card_launch_some', count: launchable, vars: { total: counted }, known: true };
}

export function elsewhereRight(launches: boolean | null): Right | null {
  if (launches === null) return null;
  return { bar: barOf(launches ? 1 : 0, 0, 1), key: launches ? 'machines.card_elsewhere_yes' : 'machines.card_elsewhere_no',
    count: null, vars: {}, known: true };
}

export function newProjectsRight(host: CardHost): Right {
  const state = host.new_projects_state;
  if (!state) return unknownRight('machines.card_new_unknown');
  const trusted = host.trusted_folders || 0;
  const counted = host.counted_folders || 0;
  if (state === 'some') {
    return { bar: barOf(trusted, 0, counted), key: 'machines.card_new_some', count: trusted, vars: { total: counted }, known: true };
  }
  const all = state === 'all';
  return { bar: barOf(all ? 1 : 0, 0, 1), key: all ? 'machines.card_new_all' : 'machines.card_new_none', count: null, vars: {}, known: true };
}

export function emphasisParts(text: string): { text: string, strong: boolean }[] {
  return text.split('**').map((part, at) => ({ text: part, strong: at % 2 === 1 })).filter((part) => part.text);
}

export function updateOf(tools: { tool?: string, version?: string | null, available_version?: string | null }[]): { tool: string, version: string } | null {
  const found = tools.find((tool) => !!tool.tool && !!tool.available_version && tool.available_version !== tool.version);
  return found ? { tool: String(found.tool), version: String(found.available_version) } : null;
}

export type ListedProject = { key?: string | null, name?: string | null, checked?: boolean, ignored?: boolean, missing?: boolean, launch_state?: string };

const projectRank = (repo: ListedProject): number => (repo.checked ? 0 : repo.launch_state === 'to_approve' ? 1 : 2);

export function listedProjects<T extends ListedProject>(repos: T[], kept: string[] | undefined): T[] {
  const place = (repo: T) => {
    const at = kept ? kept.indexOf(String(repo.key)) : -1;
    return at < 0 ? Number.MAX_SAFE_INTEGER : at;
  };
  return repos.filter((repo) => (repo.checked || !repo.ignored) && (repo.checked || !repo.missing))
    .sort((a, b) => place(a) - place(b) || projectRank(a) - projectRank(b) || byText(a.name, b.name));
}

export function toggledRight(open: Record<string, string>, id: string | number, kind: string): Record<string, string> {
  const rest = Object.fromEntries(Object.entries(open).filter(([machine]) => machine !== String(id)));
  return open[String(id)] === kind ? rest : { ...rest, [String(id)]: kind };
}

export const openedPath = (id: string | number): string => `/machines/m/${encodeURIComponent(String(id))}`;

export function openedTarget(segments: string[] | null | undefined): { machine: string } | null {
  const [head, id] = segments || [];
  if (head !== 'm' || !id) return null;
  try { return { machine: decodeURIComponent(id) }; } catch (e) { return null; }
}
