import { api, h } from '../core/core.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { filterItems, filterVisible, launchesElsewhere, unreadAt } from './machines-view-pure.ts';
import { folderName, ignoredRepos, trustOf } from './machines-board-pure.ts';
import { SEARCH_FROM, listedProjects } from './machines-cards-pure.ts';
import { sectionIgnores, unreadLine } from './machines-inventory.ts';
import { createRightCells } from './machines-cells-switches.ts';
import { CHOICES, changeable, message, onMachine, projectHref, toggle } from './machines-cells-parts.ts';
import type { BoardColumn, CellsContext, ScreenModel } from './machines-cells-parts.ts';
import type { RepoIn } from './machines-inventory-types.ts';

export type RightKind = 'launch' | 'elsewhere' | 'new';

type CardRepo = RepoIn & { launch_state?: string };

const queries: Map<string, string> = new Map();
const orders: Map<string, string[]> = new Map();

export function forgetOrder(machineId: string | number): void {
  orders.delete(String(machineId));
}

export function createRightsPanels(ctx: CellsContext) {
  const { launchCell, projectToggle } = createRightCells(ctx);

  function projectRow(column: BoardColumn, repo: CardRepo, m: ScreenModel): HTMLElement {
    const msg = message();
    const waits = repo.launch_state === 'to_approve';
    return h('div', { class: `mcard-item${repo.checked ? '' : ' off'}` },
      h('span', { class: 'mcard-item-name' },
        h('a', { class: 'ml-name-link', href: projectHref(column.name || '', repo, m.claimed), text: repo.name || repo.key }),
        waits ? h('span', { class: 'mcard-gold', text: tp('machines.card_waits') }) : null),
      h('span', { class: 'mono mcard-item-path', text: repo.path, title: repo.path }),
      projectToggle(column, repo, msg),
      msg);
  }

  function launchPanel(column: BoardColumn, m: ScreenModel): unknown[] {
    if (unreadAt('projects', column.unread)) return [unreadLine('projects')];
    const key = String(column.id);
    const all = (column.host && column.host.repositories || []) as CardRepo[];
    const listed = listedProjects(all, orders.get(key));
    orders.set(key, listed.map((repo) => String(repo.key)));
    const ignored = column.host ? ignoredRepos(column.host) : [];
    const rows = h('div', { class: 'mcard-items' });
    const draw = (query: string) => {
      const found = filterItems(listed, query, (repo) => [repo.name, repo.path]);
      rows.replaceChildren(...(found.length ? found.map((repo) => projectRow(column, repo, m))
        : [h('p', { class: 'ml-muted', text: tp(listed.length ? 'machines.filter_none' : 'machines.no_depot_declared') })]));
    };
    const filterKey = `filter|projects|${column.id}`;
    const query = queries.get(key) || '';
    let search: HTMLInputElement | null = null;
    if (filterVisible({ n: listed.length, query, focused: ctx.getFocusedKey() === `field|${filterKey}`, wasShown: queries.has(key) })) {
      const input = h('input', { type: 'search', class: 'mb-filter ml-search mcard-search', value: query,
        placeholder: tp('machines.search_project'), 'aria-label': onMachine(tp('machines.search_project'), column),
        autocomplete: 'off', spellcheck: 'false', dataset: { key: filterKey, pollFree: '' } });
      input.addEventListener('input', () => { queries.set(key, input.value); draw(input.value); });
      search = input;
    }
    draw(listed.length >= SEARCH_FROM ? query : '');
    return [search, rows, ignored.length && column.host ? sectionIgnores(column.host, ignored, ctx.reload, m.claimed) : null];
  }

  function elsewherePanel(column: BoardColumn, m: ScreenModel): unknown[] {
    const msg = message();
    const label = tp('machines.card_elsewhere_label');
    return [h('div', { class: 'mcard-item' },
      h('span', { class: 'mcard-item-name', text: label }),
      launchCell(column, msg, m.machines), msg)];
  }

  function folderRow(column: BoardColumn, path: string, on: boolean): HTMLElement {
    const msg = message();
    const label = tp('machines.card_accept_new');
    const what = onMachine(`${label} · ${folderName(path)}`, column);
    const control = changeable(column)
      ? toggle(on, what, `trust|${column.id}|${path}`, msg, (button) => ctx.save(button, msg,
        () => api('POST', CHOICES, { machine_id: column.id, kind: 'trusted_root', key: path, state: on ? 'excluded' : 'confirmed' })))
      : h('span', { class: 'ml-cell-txt', text: tp(on ? 'machines.state_approved' : 'machines.state_excluded') });
    return h('div', { class: 'mcard-item' },
      h('span', { class: 'mcard-item-name', text: label }),
      h('span', { class: 'mono mcard-item-path', text: path, title: path }),
      control, msg);
  }

  function newPanel(column: BoardColumn): unknown[] {
    if (unreadAt('folders', column.unread)) return [unreadLine('folders')];
    const trust = trustOf(column.host);
    if (!trust) return [h('p', { class: 'ml-muted', text: tp('machines.no_root') })];
    return [
      trust.roots.map((root) => folderRow(column, root.path || '', !!root.trust_new)),
      h('p', { class: 'mcard-note', text: tp(trust.trusted.length ? 'machines.card_note_trusted' : 'machines.card_note_asks') }),
    ];
  }

  function rightPanel(column: BoardColumn, kind: RightKind, m: ScreenModel): HTMLElement | null {
    if (kind === 'elsewhere' && launchesElsewhere(column.host, m.machines) === null) return null;
    const content = kind === 'launch' ? launchPanel(column, m)
      : kind === 'elsewhere' ? elsewherePanel(column, m) : newPanel(column);
    return h('div', { class: 'mcard-in', id: `mcard-in-${column.id}-${kind}` }, content);
  }

  return { rightPanel };
}
