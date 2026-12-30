
import { $, $$, ago, api, clear, errorBox, h, machineLabel, navigate, tag, when } from '../core/core.ts';
import { missedTick, errorStatus } from '../core/core-pure.ts';
import { getCurrentUser, stamp } from '../shell/state.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { admT, adminViewState, filterMachines, filterUsers, functionalRows, healthCards,
  readViewMode, sanitizeOverview, updateLine, writeViewMode } from './admin-console-pure.ts';
import { buildConductCardModel, conductT, sanitizeConductTelemetry } from './admin-conduct-pure.ts';
import { MIN_USES_FOR_RATE, buildCommandsCardModel, commandsT, sanitizeCommandUsage } from './admin-commands-pure.ts';
import { buildEncryptionCardModel, encryptionT, sanitizeEncryption } from './admin-encryption-pure.ts';
import { drawLoginJournal } from '../account/login-journal.ts';
import type { Reply } from '../../../tests/front/types/api.generated.js';

export type Overview = ReturnType<typeof sanitizeOverview>;
export type EncryptionStatus = ReturnType<typeof sanitizeEncryption>;
export type ConductTelemetry = ReturnType<typeof sanitizeConductTelemetry>;
export type CommandsTelemetry = ReturnType<typeof sanitizeCommandUsage>;
export type AdmUpdate = import('./admin-console-pure.ts').AdmUpdate;
export type AdmSystem = import('./admin-console-pure.ts').AdmSystem;
export type AdmUser = import('./admin-console-pure.ts').AdmUser;
export type AdmOrg = import('./admin-console-pure.ts').AdmOrg;
export type AdmMachine = import('./admin-console-pure.ts').AdmMachine;
export type CardAgent = import('./admin-commands-pure.ts').CardAgent;

// Keep console filters across 20 s polls so an active search is not lost.
const admState: {query: string, sort: string, machines: string, conductWindow: string, commandsWindow: string} = { query: '', sort: 'created', machines: 'all', conductWindow: '7d', commandsWindow: '7d' };

function storage(): import('./admin-console-pure.ts').AdmStorage|null {
  try { return window.localStorage; } catch (e) { return null; }
}

export function syncAdminChrome(session: {platform_admin?: boolean}|null|undefined) {
  const view = adminViewState(session, storage());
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

addEventListener('odea:lang', () => { syncAdminChrome(currentUserSession()); });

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

// Cache last payloads so filter and window toggles redraw without refetching.
let lastOverview: Overview|null = null;
let lastEncryption: EncryptionStatus = null;
let lastConduct: ConductTelemetry|null = null;
let lastCommands: CommandsTelemetry|null = null;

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
  const zones: Record<string, HTMLElement> = {};
  for (const z of (([...$$('[data-adm-zone]', page)]) as HTMLElement[])) zones[z.dataset.admZone || ''] = z;

  let raw;
  let telemetry = null;
  let logins: Reply<'GET /api/v3/ui/logins'>|null = null;
  try {
    // Functional telemetry is optional: keep section with placeholder when absent.
    const readTelemetry = api('GET', '/api/v3/admin/telemetry/functional', undefined, opts)
      .catch((e) => (missedTick(e) ? Promise.reject(e) : null));
    const readLogins = (api('GET', '/api/v3/ui/logins?limit=200', undefined, opts) as Promise<Reply<'GET /api/v3/ui/logins'>>)
      .catch((e) => (missedTick(e) ? Promise.reject(e) : null));
    [raw, telemetry, logins] = await Promise.all([
      api('GET', '/api/v3/admin/overview', undefined, opts) as Promise<Reply<'GET /api/v3/admin/overview'>>,
      readTelemetry, readLogins]);
  } catch (e) {
    if (missedTick(e)) return; // keep existing view until next poll
    if (errorStatus(e) === 403) {
      navigate('/');
      return;
    }
    if (errorStatus(e) !== 401) {
      clear(zones.health).appendChild(errorBox(e));
    }
    return;
  }
  lastOverview = sanitizeOverview(raw);
  lastEncryption = sanitizeEncryption(raw?.encryption);
  lastConduct = sanitizeConductTelemetry(telemetry);
  lastCommands = sanitizeCommandUsage(telemetry);
  const stampEl = $('[data-adm-stamp]', page);
  if (stampEl) stampEl.textContent = stamp();

  drawHealth(zones.health, lastOverview.system);
  drawUpdate(zones.update, lastOverview.update);
  drawEncryption(zones.encryption, lastEncryption);
  redrawLists(page, lastOverview);
  drawConduct(zones.conduct, lastConduct);
  drawCommands(zones.commands, lastCommands);
  drawTelemetry(zones.telemetry, functionalRows(telemetry));
  if (logins) drawLoginJournal(zones.logins, logins);
}

function mountConsole(el: HTMLElement) {
  const queryInput = h('input', { type: 'search', class: 'adm-search', 'data-adm-query': '',
    placeholder: admT('adm.search_ph'), value: admState.query,
    'aria-label': admT('adm.search_ph'),
    oninput: (ev: Event) => { admState.query = (ev.currentTarget as HTMLInputElement).value; redrawAll(); } });
  const sort = h('select', { class: 'adm-sort', 'data-adm-sort': '',
    'aria-label': admT('adm.sort_login'),
    onchange: (ev: Event) => { admState.sort = (ev.currentTarget as HTMLSelectElement).value; redrawAll(); } },
  ['created', 'login', 'machines', 'sessions'].map((k) => h('option', { value: k,
    selected: admState.sort === k, text: admT('adm.sort_' + k) })));
  const machineSeg = () => h('div', { class: 'seg adm-seg', role: 'group', 'aria-label': admT('adm.machines') },
    ['all', 'online', 'retired'].map((f) => h('button', {
      type: 'button', class: admState.machines === f ? 'on' : '',
      'aria-pressed': admState.machines === f ? 'true' : 'false',
      onclick: (ev: Event) => {
        admState.machines = f;
        const target = (ev.currentTarget as HTMLElement);
        for (const b of ((target.parentNode?.children || []) as HTMLCollectionOf<Element>)) b.classList.remove('on');
        target.classList.add('on');
        redrawAll();
      } },
    admT('adm.machines_' + f))));
  const conductSeg = () => h('div', { class: 'seg adm-conduct-seg', role: 'group', 'aria-label': conductT('cond.title') },
    ['7d', '30d'].map((w) => h('button', {
      type: 'button', class: admState.conductWindow === w ? 'on' : '',
      'aria-pressed': admState.conductWindow === w ? 'true' : 'false',
      onclick: (ev: Event) => {
        admState.conductWindow = w;
        const target = (ev.currentTarget as HTMLElement);
        for (const b of ((target.parentNode?.children || []) as HTMLCollectionOf<Element>)) {
          b.classList.remove('on');
          b.setAttribute('aria-pressed', 'false');
        }
        target.classList.add('on');
        target.setAttribute('aria-pressed', 'true');
        const zone = $('[data-adm-zone="conduct"]', el);
        if (zone) drawConduct(zone, lastConduct);
      } },
    conductT('cond.win_' + w))));
  const commandsSeg = () => h('div', { class: 'seg adm-conduct-seg', role: 'group', 'aria-label': commandsT('cmd.title') },
    ['7d', '30d'].map((w) => h('button', {
      type: 'button', class: admState.commandsWindow === w ? 'on' : '',
      'aria-pressed': admState.commandsWindow === w ? 'true' : 'false',
      onclick: (ev: Event) => {
        admState.commandsWindow = w;
        const target = (ev.currentTarget as HTMLElement);
        for (const b of ((target.parentNode?.children || []) as HTMLCollectionOf<Element>)) {
          b.classList.toggle('on', b === target);
          b.setAttribute('aria-pressed', b === target ? 'true' : 'false');
        }
        drawCommands($('[data-adm-zone="commands"]', el), lastCommands);
      } },
    commandsT('cmd.win_' + w))));
  return el.appendChild(h('div', { class: 'adm-page' },
    h('div', { class: 'adm-title' },
      h('div', null, h('h1', { text: admT('adm.title') }),
        h('p', { class: 'faint', text: admT('adm.subtitle') })),
      standardViewSwitch(),
      h('span', { class: 'adm-update faint', 'data-adm-stamp': '' })),
    h('div', { class: 'adm-grid' },
      h('section', { class: 'panel adm-section', 'aria-label': admT('adm.health') },
        h('div', { class: 'section-title' }, h('span', { text: admT('adm.health') })),
        h('div', { 'data-adm-zone': 'health' }),
        h('div', { 'data-adm-zone': 'update' })),
      h('section', { class: 'panel adm-section', 'aria-label': encryptionT('enc.title') },
        h('div', { class: 'section-title' }, h('span', { text: encryptionT('enc.title') })),
        h('div', { 'data-adm-zone': 'encryption' })),
      h('section', { class: 'panel adm-section adm-conduct-section', 'aria-label': conductT('cond.title') },
        h('div', { class: 'adm-conduct-head' },
          h('div', { class: 'section-title' }, h('span', { text: conductT('cond.title') })),
          conductSeg()),
        h('div', { 'data-adm-zone': 'conduct' })),
      h('section', { class: 'panel adm-section adm-wide', 'aria-label': commandsT('cmd.title') },
        h('div', { class: 'adm-conduct-head' },
          h('div', { class: 'section-title' }, h('span', { text: commandsT('cmd.title') })),
          commandsSeg()),
        h('div', { 'data-adm-zone': 'commands' })),
      h('section', { class: 'panel adm-section', 'aria-label': admT('adm.users_orgs') },
        h('div', { class: 'section-title' }, h('span', { text: admT('adm.users_orgs') })),
        h('div', { class: 'adm-controls' }, queryInput, sort),
        h('div', { 'data-adm-zone': 'users' }),
        h('div', { class: 'adm-orgs', 'data-adm-orgs': '' })),
      h('section', { class: 'panel adm-section', 'aria-label': admT('adm.machines') },
        h('div', { class: 'section-title' }, h('span', { text: admT('adm.machines') })),
        machineSeg(),
        h('div', { 'data-adm-zone': 'machines' })),
      h('section', { class: 'panel adm-section', 'aria-label': admT('adm.telemetry') },
        h('div', { class: 'section-title' }, h('span', { text: admT('adm.telemetry') })),
        h('div', { 'data-adm-zone': 'telemetry' })),
      h('section', { class: 'panel adm-section adm-wide', 'aria-label': tp('admin.journal_title') },
        h('div', { 'data-adm-zone': 'logins' })))));
}

function redrawAll() {
  const page = $('.adm-page');
  if (page && lastOverview) redrawLists(page, lastOverview);
}

function drawHealth(zone: HTMLElement, system: AdmSystem) {
  const cards = healthCards(system);
  clear(zone).appendChild(h('div', { class: 'adm-cards' },
    cards.map((c) => h('div', { class: `adm-card${c.tone ? ' ' + c.tone : ''}` },
      h('span', { class: 'adm-card-label', text: c.label }),
      h('span', { class: 'adm-card-value', text: c.value })))));
}

function drawUpdate(zone: HTMLElement, update: AdmUpdate|null) {
  const line = updateLine(update);
  clear(zone);
  if (!line) return;
  zone.appendChild(h('p', { class: `adm-release${line.tone ? ' ' + line.tone : ''}` },
    h('span', { text: line.text }),
    line.link ? h('a', { href: line.link.href, target: '_blank', rel: 'noopener noreferrer', text: line.link.label }) : null));
}

function drawEncryption(zone: HTMLElement|null, status: EncryptionStatus) {
  if (!zone) return;
  const section = zone.closest('section');
  const model = buildEncryptionCardModel(status);
  if (section) section.hidden = !model.available;
  clear(zone);
  if (!model.available) return;
  zone.appendChild(h('div', { class: 'adm-cards' },
    model.cards.map((card) => h('div', { class: `adm-card${card.tone ? ' ' + card.tone : ''}` },
      h('span', { class: 'adm-card-label', text: card.label }),
      h('span', { class: 'adm-card-value', text: card.value })))));
  if (model.unknownAlert) {
    zone.appendChild(h('div', { class: 'adm-conduct-more bad', text: model.unknownAlert }));
  }
  if (model.decryptHint) {
    zone.appendChild(h('div', { class: 'adm-conduct-more faint', text: model.decryptHint }));
  }
  if (model.formerKeys.length) {
    zone.appendChild(h('div', { class: 'adm-conduct-sub faint', text: encryptionT('enc.former_table_title') }));
    zone.appendChild(h('div', { class: 'adm-scroll' }, h('table', { class: 'adm-conduct-table' },
      h('thead', null, h('tr', null,
        h('th', { text: encryptionT('enc.col_key_id') }),
        h('th', { class: 'num', text: encryptionT('enc.col_rows') }),
        h('th', { class: 'num', text: encryptionT('enc.col_attachments') }),
        h('th', { text: encryptionT('enc.col_removal') }))),
      h('tbody', null, model.formerKeys.map((item) => h('tr', null,
        h('td', { class: 'adm-conduct-name mono', text: item.keyID }),
        h('td', { class: 'num mono', text: String(item.remainingRows) }),
        h('td', { class: 'num mono', text: String(item.remainingAttachments) }),
        h('td', { class: item.statusTone, text: item.statusLabel })))))));
  }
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

function orgLine(o: AdmOrg) {
  return h('div', { class: 'adm-row' },
    h('span', { class: 'adm-who' }, h('b', { text: o.name })),
    h('span', { class: 'adm-facts faint', text: admT('adm.org_members', { n: o.member_count || 0, t: o.team_count || 0 }) }));
}

function machineLine(m: AdmMachine) {
  return h('div', { class: 'adm-row' },
    machineLabel(m.name),
    m.retired ? tag(admT('adm.machine_retired'), 'warn')
      : tag(admT(m.online ? 'adm.machine_online' : 'adm.machine_offline'),
        m.online ? 'frais' : 'faint'),
    h('span', { class: 'adm-faint faint', text: m.owner_login || '—' }),
    h('span', { class: 'adm-when faint',
      text: m.last_seen_at ? admT('adm.machine_seen', { quand: ago(m.last_seen_at) }) : admT('adm.machine_never') }));
}

function drawConduct(zone: HTMLElement|null, sanitized: ConductTelemetry|null) {
  if (!zone) return;
  const model = buildConductCardModel(sanitized, admState.conductWindow, { maxAgents: 8 });
  clear(zone);
  if (!model.available) {
    zone.appendChild(h('div', { class: 'empty', text: conductT('cond.unavailable') }));
    return;
  }
  const kpiBar = h('div', { class: 'adm-conduct-kpis' },
    model.kpis.map((k) => h('div', { class: `adm-card${k.tone ? ' ' + k.tone : ''}` },
      h('span', { class: 'adm-card-label', text: k.label }),
      h('span', { class: 'adm-card-value', text: k.value }))));
  zone.appendChild(kpiBar);

  if (model.empty) {
    zone.appendChild(h('div', { class: 'empty adm-conduct-empty', text: conductT('cond.empty', { days: model.days }) }));
    return;
  }

  if (model.rules.length) {
    zone.appendChild(h('div', { class: 'adm-conduct-sub faint', text: conductT('cond.by_rule') }));
    zone.appendChild(h('table', { class: 'adm-conduct-table' },
      h('thead', null, h('tr', null,
        h('th', { text: conductT('cond.col_rule') }),
        h('th', { class: 'num', text: conductT('cond.col_reminded') }),
        h('th', { class: 'num', text: conductT('cond.col_followed') }),
        h('th', { class: 'num', text: conductT('cond.col_ignored') }),
        h('th', { class: 'num', text: conductT('cond.col_blocked') }),
        h('th', { class: 'num', text: conductT('cond.col_rate') }))),
      h('tbody', null, model.rules.map((r) => h('tr', null,
        h('td', { class: 'adm-conduct-name', title: r.rule, text: r.label }),
        h('td', { class: 'num mono', text: String(r.reminded) }),
        h('td', { class: 'num mono', text: String(r.followed) }),
        h('td', { class: 'num mono', text: String(r.ignored) }),
        h('td', { class: `num mono${r.blockedTone ? ' ' + r.blockedTone : ''}`, text: String(r.blocked) }),
        h('td', { class: `num mono${r.rateTone ? ' ' + r.rateTone : ''}`, text: r.rateText }))))));
  }

  if (model.agents.length) {
    zone.appendChild(h('div', { class: 'adm-conduct-sub faint', text: conductT('cond.by_agent') }));
    zone.appendChild(h('table', { class: 'adm-conduct-table' },
      h('thead', null, h('tr', null,
        h('th', { text: conductT('cond.col_agent') }),
        h('th', { class: 'num', text: conductT('cond.col_reminded') }),
        h('th', { class: 'num', text: conductT('cond.col_followed') }),
        h('th', { class: 'num', text: conductT('cond.col_ignored') }),
        h('th', { class: 'num', text: conductT('cond.col_blocked') }),
        h('th', { class: 'num', text: conductT('cond.col_rate') }))),
      h('tbody', null, model.agents.map((a) => h('tr', null,
        h('td', { class: 'adm-conduct-name mono', text: a.handle }),
        h('td', { class: 'num mono', text: String(a.reminded) }),
        h('td', { class: 'num mono', text: String(a.followed) }),
        h('td', { class: 'num mono', text: String(a.ignored) }),
        h('td', { class: `num mono${a.blockedTone ? ' ' + a.blockedTone : ''}`, text: String(a.blocked) }),
        h('td', { class: `num mono${a.rateTone ? ' ' + a.rateTone : ''}`, text: a.rateText }))))));
    if (model.extraAgentCount > 0) {
      zone.appendChild(h('div', { class: 'adm-conduct-more faint', text: conductT('cond.more_agents', { n: model.extraAgentCount }) }));
    }
  }
}

function commandsTable(cols: {label: string, tip?: string|null, num?: boolean}[], rows: HTMLElement[][]) {
  return h('div', { class: 'adm-scroll' }, h('table', { class: 'adm-conduct-table' },
    h('thead', null, h('tr', null, cols.map((c) => h('th', { class: c.num ? 'num' : '', title: c.tip || null, text: c.label })))),
    h('tbody', null, rows.map((cells) => h('tr', null, cells)))));
}

function drawCommands(zone: HTMLElement|null, sanitized: CommandsTelemetry|null) {
  if (!zone) return;
  const model = buildCommandsCardModel(sanitized, admState.commandsWindow);
  clear(zone);
  if (!model.available || model.empty) {
    zone.appendChild(h('div', { class: 'empty adm-conduct-empty',
      text: model.available ? commandsT('cmd.empty', { days: model.days }) : commandsT('cmd.unavailable') }));
    return;
  }
  const col = (key: string, tip?: boolean) => ({ label: commandsT('cmd.col_' + key), tip: tip ? commandsT('cmd.tip_' + key) : null, num: true });
  const name = (text: string) => h('td', { class: 'adm-conduct-name mono', text });
  const num = (v: number|string, tone?: string) => h('td', { class: `num mono${tone ? ' ' + tone : ''}`, text: String(v) });
  const counts = [col('uses'), col('failures', true), col('refused', true)];
  const countCells = (x: {uses: number, failures: string, tone: string, refused: number}) => [num(x.uses), num(x.failures, x.tone), num(x.refused)];

  zone.appendChild(commandsTable(
    [{ label: commandsT('cmd.col_command') }, ...counts, { label: commandsT('cmd.col_error') }, col('p50', true), col('p95', true)],
    model.commands.flatMap((c) => [[name(c.command), ...countCells(c),
      h('td', { class: 'mono faint', text: c.error }), num(c.p50), num(c.p95)],
    ...c.reasons.map((r: {label: string, uses: number, names: string}) => [h('td', { class: 'faint', colspan: '7',
      text: `↳ ${r.label}: ${r.uses}${r.names ? ` (${r.names})` : ''}` })])])));
  if (model.extraCommands) {
    zone.appendChild(h('div', { class: 'adm-conduct-more faint', text: commandsT('cmd.more', { n: model.extraCommands }) }));
  }

  const agents = (title: string, tip: string|null, rows: CardAgent[]) => h('div', null,
    h('div', { class: 'adm-conduct-sub faint', title: tip, text: title }),
    rows.length
      ? commandsTable([{ label: commandsT('cmd.col_agent') }, ...counts], rows.map((a) => [name(a.handle), ...countCells(a)]))
      : h('div', { class: 'faint', text: commandsT('cmd.no_failing') }));
  if (model.active.length) {
    zone.appendChild(h('div', { class: 'adm-commands-agents' },
      agents(commandsT('cmd.most_active'), null, model.active),
      agents(commandsT('cmd.most_failing'), commandsT('cmd.most_failing_tip', { n: MIN_USES_FOR_RATE }), model.failing)));
  }
}

function drawTelemetry(zone: HTMLElement, rows: ReturnType<typeof functionalRows>) {

  const section = zone.closest('section');
  if (section) section.hidden = !rows.length;
  clear(zone);
  if (!rows.length) return;
  zone.appendChild(h('div', { class: 'card adm-telemetry' },
    rows.slice(0, 20).map((x) => h('div', { class: 'adm-row' },
      h('span', { class: 'adm-who' }, h('b', { text: x.name })),
      h('span', { class: 'adm-facts faint', text: x.summary }),
      h('span', { class: 'adm-when faint', text: x.detail })))));
}

function redrawLists(page: HTMLElement, overview: Overview) {
  const usersZone = $('[data-adm-zone="users"]', page);
  const orgsZone = $('[data-adm-orgs]', page);
  const machinesZone = $('[data-adm-zone="machines"]', page);
  if (!usersZone) return;

  const users = filterUsers(overview.users, { query: admState.query, sort: admState.sort });
  clear(usersZone).appendChild(users.length
    ? h('div', { class: 'adm-list' }, users.map(userLine))
    : h('div', { class: 'empty', text: admT('adm.empty_users') }));

  if (orgsZone) {
    const orgs = overview.organizations || [];
    clear(orgsZone).appendChild(orgs.length
      ? h('div', { class: 'adm-list' }, orgs.map(orgLine))
      : h('div', { class: 'empty', text: admT('adm.empty_orgs') }));
  }

  if (machinesZone) {
    const machines = filterMachines(overview.machines,
      { query: admState.query, filter: admState.machines });
    clear(machinesZone).appendChild(machines.length
      ? h('div', { class: 'adm-list' }, machines.map(machineLine))
      : h('div', { class: 'empty', text: admT('adm.empty_machines') }));
  }
}
