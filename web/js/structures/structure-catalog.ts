import { appendAll, clear, h } from '../core/core-dom.ts';
import { formatDayMonth } from '../core/formats-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';
import type { StructureLine } from './structure-catalog-pure.ts';
import { head } from './structure-panel.ts';

export interface Shelf {
  lines: readonly StructureLine[];
  reasons: Readonly<Record<number, string>>;
  open: boolean;
  failure: string;
  toggle(): void;
  restore: ((id: number) => void) | null;
  duplicate: ((line: StructureLine) => void) | null;
}

const gesture = (act: string, id: number, disabled: boolean, onclick: () => void): HTMLElement => h('button', {
  type: 'button', class: 'btn small', dataset: { act, structure: id }, text: tp(`structures.${act}`), disabled, onclick,
}) as HTMLElement;

function archivedCard(line: StructureLine, shelf: Shelf, unsaved: boolean): HTMLElement {
  const { restore, duplicate } = shelf;
  const date = formatDayMonth(new Date(line.archived_at || ''));
  const reason = shelf.reasons[line.id];
  return h('li', { class: 'st-card', dataset: { archived: String(line.id) } },
    h('div', { class: 'st-card-head' }, h('strong', { text: line.name }), h('span', { class: 'st-chip-state', text: tp('structures.status_archived') })),
    h('p', { class: 'st-meta', text: reason ? tp('structures.archived_why', { date, reason }) : tp('structures.archived_on', { date }) }),
    restore && duplicate ? h('div', { class: 'st-card-acts' }, gesture('restore', line.id, false, () => restore(line.id)),
      gesture('duplicate', line.id, unsaved, () => duplicate(line))) : null) as HTMLElement;
}

export function archivedSection(shelf: Shelf, unsaved: boolean): unknown[] {
  if (!shelf.lines.length) return [];
  return [
    h('button', { type: 'button', class: 'btn small st-shelf', dataset: { act: 'shelf' }, 'aria-expanded': String(shelf.open),
      text: tp('structures.archived_count', { count: shelf.lines.length }), onclick: shelf.toggle }),
    shelf.failure ? h('p', { class: 'st-note', role: 'status', text: shelf.failure }) : null,
    shelf.open ? h('ul', { class: 'st-list' }, shelf.lines.map((line) => archivedCard(line, shelf, unsaved))) : null,
  ];
}

export function paintStructures(panel: HTMLElement, lines: readonly StructureLine[], shown: number, unsaved: boolean,
  onOpen: (id: number) => void, onClose: () => void, shelf: Shelf): void {
  clear(panel);
  appendAll(panel, [
    head(tp('structures.catalog'), onClose),
    unsaved ? h('p', { class: 'st-note', text: tp('structures.catalog_save_first') }) : null,
    h('ul', { class: 'st-list' }, lines.map((line) => h('li', {},
      h('button', {
        type: 'button', class: line.id === shown ? 'st-card st-current' : 'st-card', dataset: { structure: line.id },
        'aria-pressed': String(line.id === shown), disabled: unsaved, onclick: () => onOpen(line.id),
      },
      h('div', { class: 'st-card-head' }, h('strong', { text: line.name }),
        h('span', { class: line.state === 'validated' ? 'st-chip-state st-strong' : 'st-chip-state', text: tp(`structures.status_${line.state}`) })),
      h('p', { class: 'st-meta', text: tp('structures.version_line', { number: line.version }) }),
      line.purpose ? h('p', { class: 'st-reason', text: line.purpose }) : null)))),
    ...archivedSection(shelf, unsaved),
  ]);
}
