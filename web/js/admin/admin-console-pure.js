// @ts-check

import { currentAppLanguage, tn } from '../i18n/i18n-pure.js';

/**
 * @typedef {object} AdmStorage
 * @property {((k: string) => (string|null))} getItem
 * @property {((k: string, v: string) => void)} setItem
 * @property {((k: string) => void)} removeItem
 *
 * @typedef {object} AdminSession
 * @property {boolean} [platform_admin]
 *
 * @typedef {object} AdminViewState
 * @property {boolean} platformAdmin
 * @property {string} mode
 * @property {boolean} adminTab
 * @property {boolean} reentry
 * @property {boolean} consoleAllowed
 *
 * @typedef {object} HealthCard
 * @property {string} key
 * @property {string} label
 * @property {string} value
 * @property {string} tone
 *
 * @typedef {object} SystemOverview
 * @property {string} [version]
 * @property {string} [commit]
 * @property {boolean} [db_ok]
 * @property {number} [active_sessions]
 * @property {number} [active_machines]
 * @property {number} [pending_enrollments]
 * @property {string[]} [unknown_migrations]
 *
 * @typedef {object} AdminUser
 * @property {number} id
 * @property {string} [login]
 * @property {string} [display_name]
 * @property {number} [machine_count]
 * @property {number} [session_count]
 *
 * @typedef {object} AdminMachine
 * @property {string} [name]
 * @property {string} [owner_login]
 * @property {string} [owner_name]
 * @property {boolean} [online]
 * @property {boolean} [retired]
 *
 * @typedef {object} SanitizedOverview
 * @property {Record<string, unknown>} system
 * @property {Array<Record<string, unknown>>} users
 * @property {Array<Record<string, unknown>>} organizations
 * @property {Array<Record<string, unknown>>} machines
 */

// Own EN/FR catalog to keep /admin isolated from the shared i18n bundle.
/** @type {Record<string, Record<string, string>>} */
const LABELS = {
  en: {
    'adm.title': 'Administration',
    'adm.tab': 'Admin',
    'adm.subtitle': 'Platform overview — fleet and accounts only, no private content',
    'adm.health': 'System health',
    'adm.users_orgs': 'Users & organizations',
    'adm.machines': 'Machines & enrollments',
    'adm.telemetry': 'Telemetry & feedback',
    'adm.telemetry_p95': 'p95 latency {ms} ms',
    'adm.health_version': 'Version',
    'adm.health_db': 'Database',
    'adm.health_sessions': 'Active sessions',
    'adm.health_machines': 'Active machines',
    'adm.health_pending': 'Pending enrollments',
    'adm.db_ok': 'reachable',
    'adm.db_ko': 'unreachable',
    'adm.health_schema': 'Database schema',
    'adm.schema_newer': 'newer than this server: {names}',
    'adm.none': '—',
    'adm.search_ph': 'Filter by login, name, machine…',
    'adm.sort_created': 'oldest first',
    'adm.sort_login': 'login',
    'adm.sort_machines': 'machines',
    'adm.sort_sessions': 'sessions',
    'adm.user_admin': 'platform admin',
    'adm.user_suspended': 'suspended',
    'adm.user_machines': '{n} machine(s)',
    'adm.user_sessions': '{n} open session(s)',
    'adm.org_members': '{n} member(s) · {t} team(s)',
    'adm.machine_online': 'online',
    'adm.machine_offline': 'offline',
    'adm.machine_retired': 'retired',
    'adm.machine_seen': 'seen {quand}',
    'adm.machine_never': 'never seen',
    'adm.machines_all': 'all',
    'adm.machines_online': 'online',
    'adm.machines_retired': 'retired',
    'adm.empty_users': 'No account yet.',
    'adm.empty_orgs': 'No organization yet.',
    'adm.empty_machines': 'No machine enrolled yet.',
    'adm.switch_standard': 'Standard user view',
    'adm.switch_standard_help': 'Hide the administration screens',
    'adm.back_admin': 'Administration console',
    'adm.back_admin_help': 'Platform overview, users, machines',
  },
  fr: {
    'adm.title': 'Administration',
    'adm.tab': 'Admin',
    'adm.subtitle': 'Vue de la plateforme — la flotte et les comptes, rien de privé',
    'adm.health': 'Santé du système',
    'adm.users_orgs': 'Comptes et organisations',
    'adm.machines': 'Machines et enrôlements',
    'adm.telemetry': 'Télémétrie et retours',
    'adm.telemetry_p95': 'latence p95 {ms} ms',
    'adm.health_version': 'Version',
    'adm.health_db': 'Base de données',
    'adm.health_sessions': 'Sessions actives',
    'adm.health_machines': 'Machines actives',
    'adm.health_pending': 'Enrôlements en attente',
    'adm.db_ok': 'joignable',
    'adm.db_ko': 'injoignable',
    'adm.health_schema': 'Schéma de la base',
    'adm.schema_newer': 'plus récent que ce serveur : {names}',
    'adm.none': '—',
    'adm.search_ph': 'Filtrer par identifiant, nom, machine…',
    'adm.sort_created': 'les plus anciens',
    'adm.sort_login': 'identifiant',
    'adm.sort_machines': 'machines',
    'adm.sort_sessions': 'sessions',
    'adm.user_admin': 'admin de la plateforme',
    'adm.user_suspended': 'suspendu',
    'adm.user_machines': '{n} machine(s)',
    'adm.user_sessions': '{n} session(s) ouverte(s)',
    'adm.org_members': '{n} membre(s) · {t} équipe(s)',
    'adm.machine_online': 'en ligne',
    'adm.machine_offline': 'hors ligne',
    'adm.machine_retired': 'retirée',
    'adm.machine_seen': 'vue {quand}',
    'adm.machine_never': 'jamais vue',
    'adm.machines_all': 'toutes',
    'adm.machines_online': 'en ligne',
    'adm.machines_retired': 'retirées',
    'adm.empty_users': 'Aucun compte pour l’instant.',
    'adm.empty_orgs': 'Aucune organisation pour l’instant.',
    'adm.empty_machines': 'Aucune machine enrôlée pour l’instant.',
    'adm.switch_standard': 'Vue utilisateur standard',
    'adm.switch_standard_help': 'Masque les écrans d’administration',
    'adm.back_admin': 'Console d’administration',
    'adm.back_admin_help': 'Vue de la plateforme, comptes, machines',
  },
};

/**
 * @typedef {object} AdmSystem
 * @property {string|null} [version]
 * @property {string|null} [commit]
 * @property {boolean|null} [db_ok]
 * @property {number} [active_sessions]
 * @property {number} [active_machines]
 * @property {number} [pending_enrollments]
 * @property {string[]|null} [unknown_migrations]
 *
 * @typedef {object} AdmUser
 * @property {number} id
 * @property {string|null} [login]
 * @property {string|null} [display_name]
 * @property {boolean} [platform_admin]
 * @property {string} [state]
 * @property {string|null} [created_at]
 * @property {number} [machine_count]
 * @property {number} [session_count]
 *
 * @typedef {object} AdmOrg
 * @property {number} id
 * @property {string|null} [name]
 * @property {number} [member_count]
 * @property {number} [team_count]
 *
 * @typedef {object} AdmMachine
 * @property {string} name
 * @property {string|null} [owner_login]
 * @property {string|null} [owner_name]
 * @property {boolean} [online]
 * @property {boolean} [retired]
 * @property {string|null} [last_seen_at]
 */

// Fallback to 'fr' before i18n.js initializes.
function admLang() {
  return currentAppLanguage() === 'en' ? 'en' : 'fr';
}

/** @param {string} key @param {Record<string, string|number>|null} [vars] @returns {string} */
export function admT(key, vars) {
  let txt = (LABELS[admLang()] && LABELS[admLang()][key]) ?? LABELS.fr[key] ?? key;
  if (vars) {
    for (const [k, v] of Object.entries(vars)) txt = txt.replaceAll(`{${k}}`, String(v));
  }
  return txt;
}

export const VIEW_MODE_KEY = 'odea.admin_view_mode';

// Swallow storage errors (e.g. private browsing).
/** @param {AdmStorage|null|undefined} storage @returns {'admin'|'standard'} */
export function readViewMode(storage) {
  try {
    const v = storage && storage.getItem(VIEW_MODE_KEY);
    return v === 'standard' ? 'standard' : 'admin';
  } catch (e) {
    return 'admin';
  }
}

// Returns false when storage throws (e.g. private browsing).
/** @param {AdmStorage|null} storage @param {unknown} mode @returns {boolean} */
export function writeViewMode(storage, mode) {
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

/** @param {AdminSession|null|undefined} session @param {AdmStorage|null|undefined} storage */
export function adminViewState(session, storage) {
  const admin = !!session && session.platform_admin === true;
  const mode = readViewMode(storage);
  return {
    platformAdmin: admin,
    mode,
    adminTab: admin && mode === 'admin',
    reentry: admin && mode === 'standard',
    consoleAllowed: admin,
  };
}

/** @param {AdmSystem|null|undefined} system @returns {{key: string, label: string, value: string, tone: string}[]} */
export function healthCards(system) {
  const s = system || {};
  /** @type {(v: number|undefined) => number} */
  const num = (v) => (typeof v === 'number' && Number.isFinite(v) ? v : 0);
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

/** @param {unknown} v @returns {string} */
function normText(v) {
  return String(v == null ? '' : v).toLowerCase().trim();
}

/** @param {string} query @param {unknown[]} fields @returns {boolean} */
function matches(query, fields) {
  const words = normText(query).split(/\s+/).filter(Boolean);
  if (!words.length) return true;
  const hay = fields.map(normText).join(' ');
  return words.every((w) => hay.includes(w));
}

/** @param {AdmUser[]|null|undefined} users @param {{query?: string, sort?: string}} [opts] @returns {AdmUser[]} */
export function filterUsers(users, { query = '', sort = 'created' } = {}) {
  const list = (users || []).filter((u) => matches(query, [u.login, u.display_name]));
  /** @type {Record<string, (a: AdmUser, b: AdmUser) => number>} */
  const by = {
    login: (a, b) => normText(a.login).localeCompare(normText(b.login)) || a.id - b.id,
    machines: (a, b) => (b.machine_count || 0) - (a.machine_count || 0) || a.id - b.id,
    sessions: (a, b) => (b.session_count || 0) - (a.session_count || 0) || a.id - b.id,
    created: (a, b) => a.id - b.id,
  };
  return [...list].sort(by[sort] || by.created);
}

/** @param {AdmMachine[]|null|undefined} machines @param {{query?: string, filter?: string}} [opts] @returns {AdmMachine[]} */
export function filterMachines(machines, { query = '', filter = 'all' } = {}) {
  return (machines || []).filter((m) => {
    if (filter === 'online' && !m.online) return false;
    if (filter === 'retired' && !m.retired) return false;
    return matches(query, [m.name, m.owner_login, m.owner_name]);
  });
}

const SYSTEM_FIELDS = ['version', 'commit', 'db_ok', 'active_sessions', 'active_machines',
  'pending_enrollments', 'unknown_migrations'];
const USER_FIELDS = ['id', 'login', 'display_name', 'platform_admin', 'state',
  'machine_count', 'session_count', 'created_at'];
const ORG_FIELDS = ['id', 'name', 'member_count', 'team_count'];
const MACHINE_FIELDS = ['name', 'owner_login', 'owner_name', 'online', 'retired',
  'last_seen_at'];

/** Allowlisted fields only, others dropped. @param {unknown} src @param {string[]} fields @returns {Record<string, unknown>} */
function pick(src, fields) {
  /** @type {Record<string, unknown>} */
  const out = {};
  if (!src || typeof src !== 'object') return out;
  const rec = /** @type {Record<string, unknown>} */ (src);
  for (const f of fields) if (rec[f] !== undefined) out[f] = rec[f];
  return out;
}

// Strict allowlist: drop any thread, message, or credential fields before rendering.
/**
 * @param {unknown} data
 * @returns {{system: AdmSystem, users: AdmUser[], organizations: AdmOrg[], machines: AdmMachine[]}}
 */
export function sanitizeOverview(data) {
  const d = /** @type {Record<string, unknown>} */ (data || {});
  /** @param {unknown} list @param {string[]} fields @returns {Record<string, unknown>[]} */
  const rows = (list, fields) => (Array.isArray(list) ? list : [])
    .filter((x) => x && typeof x === 'object')
    .map((x) => pick(x, fields));
  // Server serializer guarantees id and counters on allowlisted rows.
  return {
    system: /** @type {AdmSystem} */ (pick(d.system, SYSTEM_FIELDS)),
    users: /** @type {AdmUser[]} */ (rows(d.users, USER_FIELDS)),
    organizations: /** @type {AdmOrg[]} */ (rows(d.organizations, ORG_FIELDS)),
    machines: /** @type {AdmMachine[]} */ (rows(d.machines, MACHINE_FIELDS)),
  };
}

/**
 * @param {{endpoints?: Array<{route: string, method: string, count: number, p95_ms: number}> | null} | null | undefined} telemetry
 * @returns {Array<{name: string, summary: string, detail: string}>}
 */
export function functionalRows(telemetry) {
  const endpoints = telemetry && Array.isArray(telemetry.endpoints) ? telemetry.endpoints : [];
  return endpoints.map((e) => ({
    name: `${e.method} ${e.route}`,
    summary: tn('admin.telemetry_calls', e.count),
    detail: admT('adm.telemetry_p95', { ms: Math.round(e.p95_ms) }),
  }));
}
