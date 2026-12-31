import { $, api, clear, errorBox, h, tag, when } from '../core/core.ts';
import { errorStatus } from '../core/core-pure.ts';
import { getCurrentUser } from '../shell/state.ts';
import { accountAction, admT, filterUsers } from './admin-console-pure.ts';
import { loadAccessLinks, accessLinkControls, administratorControls } from './admin-console-access.ts';
import { administrationAccountZone } from './admin-console-new-account.ts';
import type { AdmData, AdmUser } from './admin-console-pure.ts';

// Kept across polls and tab switches so an active search is not lost.
const controls = { query: '', sort: 'created' };
let users: AdmUser[] = [];
// The account whose suspension waits for a confirmation.
let confirming: number|null = null;
let failure: { id: number, error: Parameters<typeof errorBox>[0] }|null = null;
let reload = () => {};

export function drawAccountsTab(panel: HTMLElement, data: AdmData, onChange: () => void) {
  users = data.overview.users;
  reload = onChange;
  if (!panel.firstChild) mount(panel);
  // A poll never rebuilds the list under an open confirmation.
  const repaint = () => {
    if (!$('.adm-access-shown, .adm-access-confirm', panel) && (confirming === null || !$('.confirm', panel))) redraw(panel);
  };
  repaint();
  void loadAccessLinks().then(repaint);
}

function mount(panel: HTMLElement) {
  const query = h('input', { type: 'search', class: 'adm-search', 'data-adm-query': '',
    placeholder: admT('adm.search_ph'), value: controls.query,
    'aria-label': admT('adm.search_ph'),
    oninput: (ev: Event) => { controls.query = (ev.currentTarget as HTMLInputElement).value; redraw(panel); } });
  const sort = h('select', { class: 'adm-sort', 'data-adm-sort': '',
    'aria-label': admT('adm.sort_login'),
    onchange: (ev: Event) => { controls.sort = (ev.currentTarget as HTMLSelectElement).value; redraw(panel); } },
  ['created', 'login', 'machines', 'sessions'].map((k) => h('option', { value: k,
    selected: controls.sort === k, text: admT('adm.sort_' + k) })));
  panel.appendChild(h('section', { class: 'panel adm-section', 'aria-label': admT('adm.tab_accounts') },
    h('div', { class: 'section-title' }, h('span', { text: admT('adm.tab_accounts') })),
    h('div', { class: 'adm-controls' }, query, sort),
    administrationAccountZone(() => reload()),
    h('div', { 'data-adm-zone': 'users' })));
}

async function setState(panel: HTMLElement, id: number, state: 'active'|'suspended', button: HTMLButtonElement) {
  button.disabled = true;
  failure = null;
  try {
    await api('PUT', `/api/v3/admin/users/${id}/state`, { state, confirm: state === 'suspended' });
    confirming = null;
    reload();
  } catch (error) {
    button.disabled = false;
    if (errorStatus(error) === 401) return;
    failure = { id, error: error as Parameters<typeof errorBox>[0] };
    redraw(panel);
  }
}

function redraw(panel: HTMLElement) {
  const shown = filterUsers(users, controls);
  clear($('[data-adm-zone="users"]', panel) as HTMLElement).appendChild(shown.length
    ? h('div', { class: 'adm-list' }, shown.map((u) => userLine(panel, u)))
    : h('div', { class: 'empty', text: admT('adm.empty_users') }));
}

function stateControls(panel: HTMLElement, u: AdmUser) {
  const action = accountAction(u, getCurrentUser()?.login ?? null);
  if (action.ownAccount) return [h('span', { class: 'faint adm-own', text: admT('adm.suspend_self') })];
  const suspending = action.next === 'suspended';
  const toggle = h('button', { class: `btn small${suspending ? ' danger' : ''}`, type: 'button',
    text: admT(suspending ? 'adm.suspend' : 'adm.reactivate'),
    onclick: (ev: Event) => {
      if (!suspending) {
        void setState(panel, u.id, 'active', ev.currentTarget as HTMLButtonElement);
        return;
      }
      confirming = u.id;
      failure = null;
      redraw(panel);
    } });
  const strip = suspending && confirming === u.id
    ? h('div', { class: 'confirm' },
      h('div', { class: 'faint', text: admT('adm.suspend_confirm', { login: u.login || '' }) }),
      h('div', { class: 'actions' },
        h('button', { class: 'btn small danger', type: 'button', text: admT('adm.suspend_do'),
          onclick: (ev: Event) => { void setState(panel, u.id, 'suspended', ev.currentTarget as HTMLButtonElement); } }),
        h('button', { class: 'btn small', type: 'button', text: admT('adm.suspend_cancel'),
          onclick: () => { confirming = null; failure = null; redraw(panel); } })))
    : null;
  return [toggle, strip, failure?.id === u.id ? errorBox(failure.error) : null];
}

function userLine(panel: HTMLElement, u: AdmUser) {
  return h('div', { class: 'adm-row' },
    h('span', { class: 'adm-who' },
      h('b', { text: u.login }),
      u.display_name && u.display_name !== u.login ? h('span', { class: 'faint', text: ` · ${u.display_name}` }) : null),
    u.platform_admin ? tag(admT('adm.user_admin'), 'op') : null,
    u.kind === 'administration' ? tag(admT('adm.kind_administration')) : null,
    u.state !== 'active' ? tag(admT('adm.user_suspended'), 'warn') : null,
    h('span', { class: 'adm-facts faint',
      text: `${admT('adm.user_machines', { n: u.machine_count || 0 })} · ${admT('adm.user_sessions', { n: u.session_count || 0 })}` }),
    h('span', { class: 'adm-when faint', text: when(u.created_at) }),
    stateControls(panel, u),
    accessLinkControls(u, () => redraw(panel)),
    administratorControls(u, () => redraw(panel), () => reload()));
}
