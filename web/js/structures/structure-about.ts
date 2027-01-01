import { appendAll, clear, h } from '../core/core-dom.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { field, head } from './structure-panel.ts';

export interface About { name: string; purpose: string }
export type AboutField = keyof About;

const NAME_MAX = 100;
const PURPOSE_MAX = 300;

export function paintAbout(panel: HTMLElement, about: About, editable: boolean, change: (next: About) => void, onClose: () => void): void {
  clear(panel);
  const held = { ...about };
  const name = h('input', { class: 'st-entry st-grow', type: 'text', maxlength: String(NAME_MAX), value: about.name,
    dataset: { field: 'about:name' }, 'aria-label': tp('structures.about_name') }) as HTMLInputElement;
  const purpose = h('textarea', { class: 'st-entry', rows: '3', maxlength: String(PURPOSE_MAX), dataset: { field: 'about:purpose' },
    placeholder: tp('structures.purpose_example'), 'aria-label': tp('structures.purpose') }) as HTMLTextAreaElement;
  name.value = about.name;
  purpose.value = about.purpose;
  name.addEventListener('change', () => {
    const typed = name.value.trim().slice(0, NAME_MAX);
    if (!typed) { name.value = held.name; return; }
    held.name = typed;
    change({ ...held });
  });
  purpose.addEventListener('change', () => {
    held.purpose = purpose.value.trim().slice(0, PURPOSE_MAX);
    change({ ...held });
  });
  const shown = (text: string): HTMLElement => h('p', { class: 'st-brief-full', text: text || '—' }) as HTMLElement;
  appendAll(panel, [
    head(tp('structures.about_title'), onClose),
    field(tp('structures.about_name'), editable ? name : shown(about.name)),
    field(tp('structures.purpose'), editable ? purpose : shown(about.purpose),
      h('p', { class: 'st-note', text: tp('structures.purpose_note') })),
  ]);
}
