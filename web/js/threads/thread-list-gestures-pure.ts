import { errorStatus, missedTick } from '../core/core-pure.ts';
import { filterThreads, normalizeQuery } from './thread-filter-pure.ts';
import { classifyThreads } from './thread-sections-pure.ts';

export type ListedRead<T> = { items: T[], total: number, complete: boolean, unread: unknown[] };

export type ListEvent =
  | { type: 'filter_pressed', filter: string }
  | { type: 'scope_pressed', scope: string }
  | { type: 'search_typed', text: string }
  | { type: 'search_escaped', field: string }
  | { type: 'thread_created' }
  | { type: 'section_pressed', key: string, folded: boolean }
  | { type: 'read_asked', options?: unknown }
  | { type: 'screen_opened' };

export type ListPorts<T> = {
  read: (paths: string[], options: unknown) => Promise<ListedRead<T>>,
  markFilter: (filter: string) => void,
  markScope: (scope: string) => void,
  showScopes: (shared: boolean) => void,
  showError: (error: unknown) => void,
  draw: () => void,
  repaint: () => void,
  clearSearch: () => void,
  saveFold: (key: string, folded: boolean) => void,
  openThread: () => void,
};

type Listed = { id: number, scope?: string, last_activity_at?: string | null };

export function listPaths(filter: string): string[] {
  if (filter === 'ouverts') return ['/api/v3/threads?state=open'];
  if (filter === 'clos') return ['/api/v3/threads?state=closed', '/api/v3/threads?state=archived'];
  return ['/api/v3/threads'];
}

export function byScope<T extends { scope?: string }>(items: T[], scope: string): T[] {
  if (scope === 'perso') return items.filter((t) => t.scope !== 'team');
  if (scope === 'partages') return items.filter((t) => t.scope === 'team');
  return items;
}

type Sectioned = Parameters<typeof classifyThreads>[0][number];

type ShownRules<T, P> = {
  search: string, nowMs: number, nameOf: (participant: P) => string[],
  takesPart: (thread: T) => boolean, isUnread: (thread: T) => boolean,
  folded: (section: { key: string, foldedByDefault?: boolean }) => boolean,
  filtered?: boolean,
};

export function shownSections<P, T extends Sectioned & { participants?: P[] | null }>(items: T[], rules: ShownRules<T, P>) {
  const searching = normalizeQuery(rules.search) !== '';
  const visible = rules.filtered ? items : filterThreads(items, rules.search, rules.nameOf);
  return classifyThreads(visible, rules)
    .map((section) => ({ ...section, folded: !searching && rules.folded(section) }));
}

export function createListGestures<T extends Listed>(ports: ListPorts<T>) {
  const state = { filter: 'ouverts', scope: 'tous', search: '', items: ([] as T[]), total: 0, complete: true, unread: ([] as unknown[]) };
  let reads = 0;

  async function read(options?: unknown) {
    const asked = ++reads;
    let answer: ListedRead<T>;
    try {
      answer = await ports.read(listPaths(state.filter), options);
    } catch (error) {
      if (!missedTick(error) && errorStatus(error) !== 401 && asked === reads) ports.showError(error);
      return;
    }
    // Race guard: a read started before an action would render the previous state.
    if (asked !== reads) return;
    const items = [...answer.items].sort((a, b) => String(b.last_activity_at || '').localeCompare(String(a.last_activity_at || ''))
      || b.id - a.id);
    const shared = items.some((t) => t.scope === 'team');
    ports.showScopes(shared);
    if (!shared && state.scope !== 'tous') {
      state.scope = 'tous';
      ports.markScope('tous');
    }
    Object.assign(state, { items: byScope(items, state.scope), total: answer.total, complete: answer.complete, unread: answer.unread });
    ports.draw();
  }

  function search(text: string) {
    state.search = text;
    ports.repaint();
  }

  async function send(event: ListEvent): Promise<void> {
    switch (event.type) {
      case 'filter_pressed':
        if (event.filter === state.filter) return;
        state.filter = event.filter;
        ports.markFilter(event.filter);
        await read();
        ports.openThread();
        return;
      case 'scope_pressed':
        if (event.scope === state.scope) return;
        state.scope = event.scope;
        ports.markScope(event.scope);
        await read();
        ports.openThread();
        return;
      case 'search_typed':
        search(event.text);
        return;
      case 'search_escaped':
        if (!event.field) return;
        ports.clearSearch();
        search('');
        return;
      case 'section_pressed':
        if (normalizeQuery(state.search) !== '') return;
        ports.saveFold(event.key, !event.folded);
        ports.repaint();
        return;
      case 'thread_created':
        if (state.filter === 'clos') {
          state.filter = 'ouverts';
          ports.markFilter('ouverts');
        }
        return;
      case 'read_asked':
        await read(event.options);
        return;
      case 'screen_opened':
        await read();
        ports.openThread();
    }
  }

  return { state, send };
}
