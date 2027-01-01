import { appendAll, clear, h } from '../core/core-dom.ts';
import { tp } from '../i18n/i18n-pure.ts';
import type { StructureLine } from './structure-catalog-pure.ts';
import { head } from './structure-panel.ts';

export function paintStructures(panel: HTMLElement, lines: readonly StructureLine[], shown: number, unsaved: boolean,
  onOpen: (id: number) => void, onClose: () => void): void {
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
  ]);
}
