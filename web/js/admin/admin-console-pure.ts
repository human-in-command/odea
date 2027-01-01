import { formatShortDayDateTime } from '../core/formats-pure.ts';
import { tn, tp } from '../i18n/i18n-pure.ts';
import type { sanitizeEncryption } from './admin-encryption-pure.ts';
import type { DomainAccountKind, DomainInstallationSetting, Reply } from '../../../tests/front/types/api.generated.js';

export type AdmStorage = {
  getItem: ((k: string) => (string|null));
  setItem: ((k: string, v: string) => void);
  removeItem: ((k: string) => void);
};
export type AdminSession = {
  platform_admin?: boolean;
  kind?: DomainAccountKind;
};
export type AdminViewState = {
  platformAdmin: boolean;
  mode: string;
  adminTab: boolean;
  reentry: boolean;
  consoleAllowed: boolean;
};
export type HealthCard = {
  key: string;
  label: string;
  value: string;
  tone: string;
};
export type SystemOverview = {
  version?: string;
  commit?: string;
  db_ok?: boolean;
  active_sessions?: number;
  active_machines?: number;
  pending_enrollments?: number;
  unknown_migrations?: string[];
};
export type AdminUser = {
  id: number;
  login?: string;
  display_name?: string;
  machine_count?: number;
  session_count?: number;
};
export type AdminMachine = {
  name?: string;
  owner_login?: string;
  owner_name?: string;
  online?: boolean;
  retired?: boolean;
};
export type SanitizedOverview = {
  system: Record<string, unknown>;
  users: Array<Record<string, unknown>>;
  organizations: Array<Record<string, unknown>>;
  machines: Array<Record<string, unknown>>;
};

export type AdmSystem = {
  version?: string|null;
  commit?: string|null;
  db_ok?: boolean|null;
  active_sessions?: number;
  active_machines?: number;
  pending_enrollments?: number;
  unknown_migrations?: string[]|null;
  missing_settings?: DomainInstallationSetting[]|null;
};
export type AdmUser = {
  id: number;
  login?: string|null;
  display_name?: string|null;
  platform_admin?: boolean;
  kind?: DomainAccountKind;
  state?: string;
  created_at?: string|null;
  machine_count?: number;
  session_count?: number;
};
export type AdmOrg = {
  id: number;
  name?: string|null;
  member_count?: number;
  team_count?: number;
};
export type AdmMachine = {
  name: string;
  owner_login?: string|null;
  owner_name?: string|null;
  online?: boolean;
  retired?: boolean;
  last_seen_at?: string|null;
};

export function admT(key: string, vars?: Record<string, string|number>|null): string {
  return tp(key, vars || undefined);
}

export const VIEW_MODE_KEY = 'odea.admin_view_mode';

// Swallow storage errors (e.g. private browsing).
export function readViewMode(storage: AdmStorage|null|undefined): 'admin'|'standard' {
  try {
    const v = storage && storage.getItem(VIEW_MODE_KEY);
    return v === 'standard' ? 'standard' : 'admin';
  } catch (e) {
    return 'admin';
  }
}

// Returns false when storage throws (e.g. private browsing).
export function writeViewMode(storage: AdmStorage|null, mode: unknown): boolean {
  const v = mode === 'standard' ? 'standard' : 'admin';
  try {
    if (!storage) return false;
    if (v === 'admin') storage.removeItem(VIEW_MODE_KEY);
    else storage.setItem(VIEW_MODE_KEY, v);
    return true;
  } catch (e) {
    return false;
  }
}

export function adminViewState(session: AdminSession|null|undefined, storage: AdmStorage|null|undefined) {
  const own = session?.kind === 'administration';
  const admin = own || (!!session && session.platform_admin === true);
  const mode = own ? 'admin' : readViewMode(storage);
  return {
    platformAdmin: admin,
    mode,
    adminTab: admin && mode === 'admin',
    reentry: admin && mode === 'standard',
    consoleAllowed: admin,
  };
}

export const ADM_TABS = ['state', 'accounts', 'organizations', 'machines', 'journal'] as const;
export type AdmTab = typeof ADM_TABS[number];
export type AdmData = {
  overview: ReturnType<typeof sanitizeOverview>;
  encryption: ReturnType<typeof sanitizeEncryption>;
};
export const TAB_KEY = 'odea.admin_tab';

export function readTab(storage: AdmStorage|null|undefined): AdmTab {
  try {
    const v = storage && storage.getItem(TAB_KEY);
    return ADM_TABS.find((tab) => tab === v) || 'state';
  } catch (e) {
    return 'state';
  }
}

// Returns false when storage throws (e.g. private browsing).
export function writeTab(storage: AdmStorage|null|undefined, tab: AdmTab): boolean {
  try {
    if (!storage) return false;
    storage.setItem(TAB_KEY, tab);
    return true;
  } catch (e) {
    return false;
  }
}

export function tabAfterKey(tab: AdmTab, key: string): AdmTab|null {
  const at = ADM_TABS.indexOf(tab);
  const last = ADM_TABS.length - 1;
  switch (key) {
    case 'ArrowRight': return ADM_TABS[at === last ? 0 : at + 1];
    case 'ArrowLeft': return ADM_TABS[at === 0 ? last : at - 1];
    case 'Home': return ADM_TABS[0];
    case 'End': return ADM_TABS[last];
    default: return null;
  }
}

export function healthCards(system: AdmSystem|null|undefined): {key: string, label: string, value: string, tone: string}[] {
  const s = system || {};
  const num: (v: number|undefined) => number = (v) => (typeof v === 'number' && Number.isFinite(v) ? v : 0);
  const unknown = s.unknown_migrations || [];
  const schema = unknown.length ? [{
    key: 'schema',
    label: admT('adm.health_schema'),
    value: admT('adm.schema_newer', { names: unknown.join(', ') }),
    tone: 'warn',
  }] : [];
  return [
    {
      key: 'version',
      label: admT('adm.health_version'),
      value: s.version ? `${s.version} · ${s.commit || '—'}` : admT('adm.none'),
      tone: '',
    },
    {
      key: 'db',
      label: admT('adm.health_db'),
      value: s.db_ok === undefined ? admT('adm.none') : admT(s.db_ok ? 'adm.db_ok' : 'adm.db_ko'),
      tone: s.db_ok === undefined ? '' : (s.db_ok ? 'ok' : 'bad'),
    },
    ...schema,
    {
      key: 'sessions',
      label: admT('adm.health_sessions'),
      value: String(num(s.active_sessions)),
      tone: num(s.active_sessions) > 0 ? 'ok' : '',
    },
    {
      key: 'machines',
      label: admT('adm.health_machines'),
      value: String(num(s.active_machines)),
      tone: '',
    },
    {
      key: 'pending',
      label: admT('adm.health_pending'),
      value: String(num(s.pending_enrollments)),
      tone: num(s.pending_enrollments) > 0 ? 'warn' : '',
    },
  ];
}

function normText(v: unknown): string {
  return String(v == null ? '' : v).toLowerCase().trim();
}

function matches(query: string, fields: unknown[]): boolean {
  const words = normText(query).split(/\s+/).filter(Boolean);
  if (!words.length) return true;
  const hay = fields.map(normText).join(' ');
  return words.every((w) => hay.includes(w));
}

export function filterUsers(users: AdmUser[]|null|undefined, { query = '', sort = 'created' }: {query?: string, sort?: string} = {}): AdmUser[] {
  const list = (users || []).filter((u) => matches(query, [u.login, u.display_name]));
  const by: Record<string, (a: AdmUser, b: AdmUser) => number> = {
    login: (a, b) => normText(a.login).localeCompare(normText(b.login)) || a.id - b.id,
    machines: (a, b) => (b.machine_count || 0) - (a.machine_count || 0) || a.id - b.id,
    sessions: (a, b) => (b.session_count || 0) - (a.session_count || 0) || a.id - b.id,
    created: (a, b) => a.id - b.id,
  };
  return [...list].sort(by[sort] || by.created);
}

export type AccountAction = {
  next: 'active'|'suspended';
  ownAccount: boolean;
};

export function accountAction(user: AdmUser, selfLogin: string|null): AccountAction {
  return {
    next: user.state === 'suspended' ? 'active' : 'suspended',
    ownAccount: !!selfLogin && user.login === selfLogin,
  };
}

export type AccessLinkRow = { id: number, user_id: number, state: string, expires_at: string };

export type AccessLinkAction =
  | { kind: 'none' }
  | { kind: 'create' }
  | { kind: 'revoke', linkId: number, expiresAt: string };

export function accessLinkAction(user: AdmUser, selfLogin: string|null, links: AccessLinkRow[]|null): AccessLinkAction {
  if (!links || accountAction(user, selfLogin).ownAccount) return { kind: 'none' };
  const pending = links.find((link) => link.user_id === user.id && link.state === 'pending');
  if (pending) return { kind: 'revoke', linkId: pending.id, expiresAt: pending.expires_at };
  return user.state === 'suspended' ? { kind: 'none' } : { kind: 'create' };
}

export function canWithdrawAdministrator(user: AdmUser, viewerKind: string|null|undefined): boolean {
  return viewerKind === 'administration' && !!user.platform_admin && user.kind !== 'administration';
}

export function accessLinkRefusalText(code: unknown, retryAfterSeconds: unknown): string|null {
  if (code === 'wrong_interface_code') return tp('lock.wrong_code');
  if (code === 'identifier_taken') return tp('adm.login_taken');
  if (code === 'invalid_field') return tp('adm.login_rule');
  if (code !== 'locked') return null;
  return tp('access.locked', { minutes: Math.ceil((Number(retryAfterSeconds) || 60) / 60) });
}

export function filterMachines(machines: AdmMachine[]|null|undefined, { query = '', filter = 'all' }: {query?: string, filter?: string} = {}): AdmMachine[] {
  return (machines || []).filter((m) => {
    if (filter === 'online' && !m.online) return false;
    if (filter === 'retired' && !m.retired) return false;
    return matches(query, [m.name, m.owner_login, m.owner_name]);
  });
}

const SYSTEM_FIELDS = ['version', 'commit', 'db_ok', 'active_sessions', 'active_machines',
  'pending_enrollments', 'unknown_migrations', 'missing_settings'];
const USER_FIELDS = ['id', 'login', 'display_name', 'platform_admin', 'kind', 'state',
  'machine_count', 'session_count', 'created_at'];
const ORG_FIELDS = ['id', 'name', 'member_count', 'team_count'];
const MACHINE_FIELDS = ['name', 'owner_login', 'owner_name', 'online', 'retired',
  'last_seen_at'];

/** Allowlisted fields only, others dropped. */
function pick(src: unknown, fields: string[]): Record<string, unknown> {
  const out: Record<string, unknown> = {};
  if (!src || typeof src !== 'object') return out;
  const rec = (src as Record<string, unknown>);
  for (const f of fields) if (rec[f] !== undefined) out[f] = rec[f];
  return out;
}

const UPDATE_FIELDS = ['state', 'checked_at', 'failing_since'];
const RELEASE_FIELDS = ['version', 'published_at', 'notes_url'];

function sanitizeUpdate(src: unknown): AdmUpdate|null {
  const out = pick(src, UPDATE_FIELDS);
  if (!out.state) return null;
  const release = pick((src as Record<string, unknown>).release, RELEASE_FIELDS);
  if (typeof release.notes_url === 'string') out.release = release;
  return out as unknown as AdmUpdate;
}

// Strict allowlist: drop any thread, message, or credential fields before rendering.
export function sanitizeOverview(data: unknown): {system: AdmSystem, update: AdmUpdate|null, users: AdmUser[], organizations: AdmOrg[], machines: AdmMachine[]} {
  const d = ((data || {}) as Record<string, unknown>);
  const rows = (list: unknown, fields: string[]): Record<string, unknown>[] => (Array.isArray(list) ? list : [])
    .filter((x) => x && typeof x === 'object')
    .map((x) => pick(x, fields));
  // Server serializer guarantees id and counters on allowlisted rows.
  return {
    system: ((pick(d.system, SYSTEM_FIELDS)) as AdmSystem),
    update: sanitizeUpdate(d.update),
    users: ((rows(d.users, USER_FIELDS)) as AdmUser[]),
    organizations: ((rows(d.organizations, ORG_FIELDS)) as AdmOrg[]),
    machines: ((rows(d.machines, MACHINE_FIELDS)) as AdmMachine[]),
  };
}

export type AdmUpdate = Reply<'GET /api/v3/admin/overview'>['update'];
export type UpdateLine = {
  tone: string;
  text: string;
  link: {href: string, label: string}|null;
};

function instant(value: string|undefined): string {
  const d = new Date(value || '');
  return Number.isNaN(d.getTime()) ? admT('adm.none') : formatShortDayDateTime(d);
}

export function updateLine(update: AdmUpdate|null|undefined): UpdateLine|null {
  if (!update) return null;
  const release = update.release;
  const vars = release ? { version: release.version, date: instant(release.published_at) } : null;
  const link = release && release.notes_url.startsWith('https://')
    ? { href: release.notes_url, label: admT('adm.update_notes') } : null;
  const line = (tone: string, text: string): UpdateLine => ({ tone, text, link });
  switch (update.state) {
    case 'disabled': return line('', admT('adm.update_disabled'));
    case 'unchecked': return line('', admT('adm.update_unchecked'));
    case 'up_to_date': return line('ok', admT('adm.update_up_to_date', { when: instant(update.checked_at) }));
    case 'update_available': return line('warn', admT('adm.update_available', vars));
    case 'not_comparable': return line('', admT('adm.update_not_comparable', vars));
    case 'unavailable': {
      const since = update.failing_since
        ? admT('adm.update_unavailable', { when: instant(update.failing_since) })
        : admT('adm.update_unreadable');
      return line('warn', vars ? `${since} ${admT('adm.update_known', vars)}` : since);
    }
    default: return null;
  }
}

export type MissingSettingRow = {
  code: DomainInstallationSetting;
  envVar: string;
  effect: string;
};

const MISSING_SETTING_VARS: Record<DomainInstallationSetting, { envVar: string, key: string }> = {
  public_url: { envVar: 'ODEA_PUBLIC_URL', key: 'adm.missing_setting_public_url' },
  passkey_rp_id: { envVar: 'ODEA_PASSKEY_RP_ID', key: 'adm.missing_setting_passkey_rp_id' },
  timezone: { envVar: 'ODEA_TIMEZONE', key: 'adm.missing_setting_timezone' },
  secret_key: { envVar: 'ODEA_SECRET_KEY', key: 'adm.missing_setting_secret_key' },
};

export function missingSettings(system: AdmSystem|null|undefined): MissingSettingRow[] {
  const list = system && Array.isArray(system.missing_settings) ? system.missing_settings : [];
  const out: MissingSettingRow[] = [];
  for (const code of list) {
    const spec = MISSING_SETTING_VARS[code];
    if (!spec) continue;
    out.push({ code, envVar: spec.envVar, effect: admT(spec.key) });
  }
  return out;
}

export function functionalRows(telemetry: {endpoints?: Array<{route: string, method: string, count: number, p95_ms: number}> | null} | null | undefined): Array<{name: string, summary: string, detail: string}> {
  const endpoints = telemetry && Array.isArray(telemetry.endpoints) ? telemetry.endpoints : [];
  return endpoints.map((e) => ({
    name: `${e.method} ${e.route}`,
    summary: tn('admin.telemetry_calls', e.count),
    detail: admT('adm.telemetry_p95', { ms: Math.round(e.p95_ms) }),
  }));
}
