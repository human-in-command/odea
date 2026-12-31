import { $, api, clear, errorBox, h, navigate } from '../core/core.ts';
import { missedTick, errorStatus } from '../core/core-pure.ts';
import { getAccountKind, getCurrentUser, stamp } from '../shell/state.ts';
import { ADM_TABS, admT, adminViewState, readTab, readViewMode, sanitizeOverview,
  tabAfterKey, writeTab, writeViewMode } from './admin-console-pure.ts';
import type { AdmData, AdmTab } from './admin-console-pure.ts';
import { sanitizeEncryption } from './admin-encryption-pure.ts';
import { drawStateTab, readStateTab } from './admin-console-state.ts';
import { drawAccountsTab } from './admin-console-accounts.ts';
import { openAdministrationForm } from './admin-console-new-account.ts';
import { drawOrganizationsTab, readOrganizationsTab } from './admin-console-organizations.ts';
import { drawMachinesTab } from './admin-console-machines.ts';
import { drawJournalTab, readJournalTab } from './admin-console-journal.ts';
import type { Reply } from '../../../tests/front/types/api.generated.js';

type TabView = {
  read?: (opts?: import('../core/core-pure.ts').ReadOptions) => Promise<unknown>;
  draw: (panel: HTMLElement, data: AdmData, extra: unknown) => void;
};

const VIEWS: Record<AdmTab, TabView> = {
  state: { read: readStateTab, draw: drawStateTab },
  accounts: { draw: (panel, data) => drawAccountsTab(panel, data, () => { void loadAdminConsole(); }) },
  organizations: { read: readOrganizationsTab,
    draw: (panel, data, extra) => drawOrganizationsTab(panel, data, extra, () => loadAdminConsole()) },
  machines: { draw: drawMachinesTab },
  journal: { read: readJournalTab, draw: (panel, _data, extra) => drawJournalTab(panel, extra) },
};

function storage(): import('./admin-console-pure.ts').AdmStorage|null {
  try { return window.localStorage; } catch (e) { return null; }
}

export function syncAdminChrome(session: {platform_admin?: boolean}|null|undefined) {
  const view = adminViewState({ ...session, kind: getAccountKind() }, storage());
  const tab = $('.tab[data-view="admin"]');
  if (tab) {
    tab.hidden = !view.adminTab;
    tab.textContent = admT('adm.tab');
  }
  const entry = $('#menu-pop .menu-item[data-view="admin"]');
  if (entry) {
    entry.hidden = !view.reentry;
    const name = $('.menu-name', entry);
    const help = $('.menu-help', entry);
    if (name) name.textContent = admT('adm.back_admin');
    if (help) help.textContent = admT('adm.back_admin_help');
  }
  const viewEl = $('#view-admin');
  if (viewEl) viewEl.setAttribute('aria-label', admT('adm.title'));
  return view;
}

addEventListener('odea:lang', () => {
  syncAdminChrome(currentUserSession());
  const page = $('.adm-page');
  if (page) {
    page.remove();
    void loadAdminConsole();
  }
});

// Restore admin mode before navigation renders /admin from standard-user view.
const reentry = $('#menu-pop .menu-item[data-view="admin"]');
if (reentry) reentry.addEventListener('click', () => {
  if (readViewMode(storage()) === 'standard') {
    writeViewMode(storage(), 'admin');
    syncAdminChrome(currentUserSession());
  }
});

function standardViewSwitch() {
  return h('button', { class: 'btn adm-switch', type: 'button',
    text: admT('adm.switch_standard'), title: admT('adm.switch_standard_help'),
    onclick: () => {
      writeViewMode(storage(), 'standard');
      syncAdminChrome(currentUserSession());
      navigate('/');
    } });
}

/** state.ts holds no platform_admin flag (set by app.ts); keep undefined here. */
function currentUserSession(): {platform_admin?: boolean}|null {
  const user = getCurrentUser();
  return user ? { platform_admin: undefined } : null;
}

// Cache last payloads so a tab switch draws before the refetch answers.
let lastData: AdmData|null = null;
const lastExtra = new Map<AdmTab, unknown>();
let activeTab: AdmTab = readTab(storage());

// Skeleton mounts once; 20 s ticks refresh data zones only to keep input focus.
export async function loadAdminConsole(opts?: import('../core/core-pure.ts').ReadOptions) {
  const el = (($('#view-admin')) as HTMLElement|null);
  if (!el) return;
  // Direct navigation to /admin exits standard-user view.
  const session = currentUserSession();
  if (session && session.platform_admin && readViewMode(storage()) === 'standard') {
    writeViewMode(storage(), 'admin');
    syncAdminChrome(session);
  }
  const page = $('.adm-page', el) || mountConsole(el);
  const tab = activeTab;
  const view = VIEWS[tab];

  let raw;
  let extra: unknown;
  try {
    [raw, extra] = await Promise.all([
      api('GET', '/api/v3/admin/overview', undefined, opts) as Promise<Reply<'GET /api/v3/admin/overview'>>,
      view.read?.(opts)]);
  } catch (e) {
    if (missedTick(e)) return; // keep existing view until next poll
    if (errorStatus(e) === 403 && getAccountKind() !== 'administration') {
      navigate('/');
      return;
    }
    if (errorStatus(e) !== 401) {
      clear($('[data-adm-error]', page) as HTMLElement).appendChild(errorBox(e));
    }
    return;
  }
  lastData = { overview: sanitizeOverview(raw), encryption: sanitizeEncryption(raw?.encryption) };
  lastExtra.set(tab, extra);
  clear($('[data-adm-error]', page) as HTMLElement);
  const stampEl = $('[data-adm-stamp]', page);
  if (stampEl) stampEl.textContent = stamp();
  view.draw(panelOf(page, tab), lastData, extra);
}

function panelOf(page: HTMLElement, tab: AdmTab): HTMLElement {
  return $(`#adm-panel-${tab}`, page) as HTMLElement;
}

function selectTab(page: HTMLElement, tab: AdmTab) {
  activeTab = tab;
  writeTab(storage(), tab);
  for (const id of ADM_TABS) {
    const button = $(`#adm-tab-${id}`, page) as HTMLElement;
    button.setAttribute('aria-selected', String(id === tab));
    button.tabIndex = id === tab ? 0 : -1;
    panelOf(page, id).hidden = id !== tab;
  }
  const view = VIEWS[tab];
  if (lastData && (!view.read || lastExtra.has(tab))) view.draw(panelOf(page, tab), lastData, lastExtra.get(tab));
  void loadAdminConsole();
}

function tabBar() {
  return h('nav', { class: 'adm-tabs', role: 'tablist', 'aria-label': admT('adm.tabs_aria') },
    ADM_TABS.map((id) => h('button', {
      type: 'button', class: 'adm-tab', role: 'tab', id: `adm-tab-${id}`,
      'aria-controls': `adm-panel-${id}`, 'aria-selected': String(id === activeTab),
      tabindex: id === activeTab ? '0' : '-1',
      text: admT('adm.tab_' + id),
      onclick: (ev: Event) => selectTab((ev.currentTarget as HTMLElement).closest('.adm-page') as HTMLElement, id),
      onkeydown: (ev: KeyboardEvent) => {
        const next = tabAfterKey(id, ev.key);
        if (!next) return;
        ev.preventDefault();
        const page = (ev.currentTarget as HTMLElement).closest('.adm-page') as HTMLElement;
        selectTab(page, next);
        ($(`#adm-tab-${next}`, page) as HTMLElement).focus();
      },
    })));
}

function separateAccountLine(): HTMLElement {
  return h('p', { class: 'faint' }, h('button', { class: 'btn small', type: 'button', text: admT('adm.separate_account'),
    onclick: (ev: Event) => {
      const page = (ev.currentTarget as HTMLElement).closest('.adm-page') as HTMLElement;
      selectTab(page, 'accounts');
      openAdministrationForm(page);
    } }));
}

function mountConsole(el: HTMLElement): HTMLElement {
  return el.appendChild(h('div', { class: 'adm-page' },
    h('div', { class: 'adm-title' },
      h('div', null, h('h1', { text: admT('adm.title') }),
        h('p', { class: 'faint', text: admT('adm.subtitle') })),
      getAccountKind() === 'administration' ? null : standardViewSwitch(),
      h('span', { class: 'adm-update faint', 'data-adm-stamp': '' })),
    getAccountKind() === 'administration' ? null : separateAccountLine(),
    tabBar(),
    h('div', { 'data-adm-error': '' }),
    ADM_TABS.map((id) => h('div', { class: 'adm-tabpanel', role: 'tabpanel', id: `adm-panel-${id}`,
      'aria-labelledby': `adm-tab-${id}`, hidden: id !== activeTab }))));
}
