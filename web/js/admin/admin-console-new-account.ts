import { $, api, clear, h } from '../core/core.ts';
import { errorStatus } from '../core/core-pure.ts';
import { admT } from './admin-console-pure.ts';
import { createdStrip, loadAccessLinks, refusalLine } from './admin-console-access.ts';
import type { Reply } from '../../../tests/front/types/api.generated.js';

function field(type: string, label: string, autocomplete: string): HTMLInputElement {
  return h('input', { type, class: 'adm-search', autocomplete, autocapitalize: 'none', spellcheck: 'false',
    required: true, placeholder: label, 'aria-label': label }) as HTMLInputElement;
}

let openAsked = false;

export function openAdministrationForm(page: HTMLElement): void {
  if ($('.adm-new-account', page)) $('.adm-new-open', page)?.click();
  else openAsked = true;
}

export function administrationAccountZone(onCreated: () => void): HTMLElement {
  const zone = h('div', { class: 'adm-new-account' });
  const closed = () => {
    clear(zone).appendChild(h('button', { class: 'btn small adm-new-open', type: 'button',
      text: admT('adm.new_admin'), onclick: () => open() }));
  };
  const open = () => {
    const login = field('text', admT('adm.new_admin_login'), 'off');
    const name = field('text', admT('adm.new_admin_name'), 'off');
    const code = field('password', admT('adm.access_code'), 'current-password');
    const submit = h('button', { class: 'btn small primary', type: 'submit', text: admT('adm.new_admin_do') }) as HTMLButtonElement;
    const failed = h('div', null);
    clear(zone).appendChild(h('form', { class: 'confirm', onsubmit: (ev: Event) => {
      ev.preventDefault();
      void create({ login: login.value, display_name: name.value, current_code: code.value }, submit, failed);
    } },
    h('div', { class: 'faint', text: admT('adm.new_admin_help') }),
    h('div', { class: 'actions' }, login, name, code, submit,
      h('button', { class: 'btn small', type: 'button', text: admT('adm.access_cancel'), onclick: closed })),
    failed));
    login.focus();
  };
  const create = async (body: { login: string, display_name: string, current_code: string },
    submit: HTMLButtonElement, failed: HTMLElement) => {
    submit.disabled = true;
    clear(failed);
    try {
      const created = await (api('POST', '/api/v3/admin/administration-accounts', body) as
        Promise<Reply<'POST /api/v3/admin/administration-accounts'>>);
      await loadAccessLinks();
      clear(zone).appendChild(createdStrip(created.login, created.url, closed));
      onCreated();
    } catch (error) {
      submit.disabled = false;
      if (errorStatus(error) === 401) return;
      failed.appendChild(refusalLine(error as Parameters<typeof refusalLine>[0]));
    }
  };
  closed();
  if (openAsked) {
    openAsked = false;
    queueMicrotask(open);
  }
  return zone;
}
