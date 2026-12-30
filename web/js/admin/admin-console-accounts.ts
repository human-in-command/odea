import { $, clear, h, tag, when } from '../core/core.ts';
import { admT, filterUsers } from './admin-console-pure.ts';
import type { AdmData, AdmUser } from './admin-console-pure.ts';

// Kept across polls and tab switches so an active search is not lost.
const controls = { query: '', sort: 'created' };
let users: AdmUser[] = [];

export function drawAccountsTab(panel: HTMLElement, data: AdmData) {
  users = data.overview.users;
  if (!panel.firstChild) mount(panel);
  redraw(panel);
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
    h('div', { 'data-adm-zone': 'users' })));
}

function redraw(panel: HTMLElement) {
  const shown = filterUsers(users, controls);
  clear($('[data-adm-zone="users"]', panel) as HTMLElement).appendChild(shown.length
    ? h('div', { class: 'adm-list' }, shown.map(userLine))
    : h('div', { class: 'empty', text: admT('adm.empty_users') }));
}

function userLine(u: AdmUser) {
  return h('div', { class: 'adm-row' },
    h('span', { class: 'adm-who' },
      h('b', { text: u.login }),
      u.display_name && u.display_name !== u.login ? h('span', { class: 'faint', text: ` · ${u.display_name}` }) : null),
    u.platform_admin ? tag(admT('adm.user_admin'), 'op') : null,
    u.state !== 'active' ? tag(admT('adm.user_suspended'), 'warn') : null,
    h('span', { class: 'adm-facts faint',
      text: `${admT('adm.user_machines', { n: u.machine_count || 0 })} · ${admT('adm.user_sessions', { n: u.session_count || 0 })}` }),
    h('span', { class: 'adm-when faint', text: when(u.created_at) }));
}
