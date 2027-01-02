import { appendAll, clear, h } from '../core/core-dom.ts';
import { tn, tp } from '../i18n/i18n-pure.ts';
import { flawOf } from './structure-acts.ts';
import { listed } from './structure-lists-pure.ts';
import { field, head } from './structure-panel.ts';
import { forgetReason } from './structure-shelf.ts';
import { source } from './structure-source.ts';

export interface About { name: string; purpose: string }
export type AboutField = keyof About;

const NAME_MAX = 100;
const PURPOSE_MAX = 300;
const REASON_MAX = 500;

export interface Archiving {
  followers: readonly string[];
  unsaved: boolean;
  send(reason: string): Promise<string>;
}

export function archiveHost(id: number, followers: readonly string[], unsaved: boolean, afterArchive: () => Promise<void>): Archiving {
  return {
    followers,
    unsaved,
    send: async (reason) => {
      try {
        await source.archive(id, reason);
      } catch (error) {
        return flawOf(error).why;
      }
      forgetReason(id);
      await afterArchive();
      return '';
    },
  };
}

function archiving(on: Archiving): HTMLElement {
  const box = h('div', { class: 'st-field' }) as HTMLElement;
  const blocked = on.followers.length ? tn('structures.archive_followed', on.followers.length, { names: listed(on.followers) })
    : on.unsaved ? tp('structures.catalog_save_first') : '';
  const button = (act: string, text: string, onclick: () => void, disabled = false): HTMLButtonElement =>
    h('button', { type: 'button', class: 'btn', dataset: { act }, text: tp(text), disabled, onclick }) as HTMLButtonElement;
  const closed = (): void => {
    clear(box);
    appendAll(box, [button('archive-open', 'structures.archive', asked, !!blocked), blocked ? h('p', { class: 'st-note', text: blocked }) : null]);
  };
  const asked = (): void => {
    const reason = h('input', { class: 'st-entry st-grow', type: 'text', maxlength: String(REASON_MAX), dataset: { field: 'about:archive' },
      placeholder: tp('structures.archive_example'), 'aria-label': tp('structures.archive_why') }) as HTMLInputElement;
    const failed = h('p', { class: 'st-note', role: 'status' }) as HTMLElement;
    const confirm = button('archive', 'structures.archive_confirm', () => {
      confirm.disabled = true;
      failed.textContent = '';
      void on.send(reason.value.trim()).then((why) => {
        failed.textContent = why;
        confirm.disabled = false;
      });
    });
    clear(box);
    appendAll(box, [h('b', { text: tp('structures.archive') }), reason,
      h('div', { class: 'st-card-acts' }, confirm, button('archive-cancel', 'common.cancel', closed)), failed]);
    reason.focus();
  };
  closed();
  return box;
}

export function paintAbout(panel: HTMLElement, about: About, editable: boolean, change: (next: About) => void, onClose: () => void,
  archive: Archiving | null): void {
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
    field(tp('structures.purpose'), ...(editable ? [purpose, h('p', { class: 'st-note', text: tp('structures.purpose_note') })] : [shown(about.purpose)])),
    ...(archive ? [h('hr'), archiving(archive)] : []),
  ]);
}
