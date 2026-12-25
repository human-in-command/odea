// @ts-check

/** @typedef {import('./repositories-pure.js').Project} Project */
/** @typedef {import('./repositories-pure.js').Machine} Machine */
/** @typedef {import('./repositories-pure.js').SheetlessRepository} SheetlessRepository */

/** @param {string | null | undefined} filePath */
const folder = (filePath) => String(filePath || '').trim().replace(/\\/g, '/').replace(/\/+$/, '').toLowerCase();

/**
 * Case-insensitive folder containment matching server session-to-project routing.
 * @param {{key?: string, path?: string} | null | undefined} d
 * @param {string | null | undefined} presencePath
 */
export function repositoryMeetsPresence(d, presencePath) {
  const a = folder(d && (d.key || d.path));
  const b = folder(presencePath);
  if (!a || !b) return false;
  return a === b || a.startsWith(b + '/') || b.startsWith(a + '/');
}

/**
 * @param {string} machine
 * @param {string} key
 */
export const sheetlessId = (machine, key) => `${machine}|${key}`;

/**
 * @param {Project[] | null | undefined} projects
 * @param {Machine[] | null | undefined} machines
 */
export function placeRepositories(projects, machines) {
  /** @type {Map<string, Project>} */
  const claimed = new Map();
  /** @type {SheetlessRepository[]} */
  const sheetless = [];
  for (const host of machines || []) {
    for (const d of host.repositories || []) {
      const project = (projects || []).find((p) => (p.presences || []).some(
        (x) => x.machine === host.machine && !x.archived_at && repositoryMeetsPresence(d, x.path)));
      if (project) claimed.set(sheetlessId(host.machine, d.key), project);
      else sheetless.push({ ...d, machine: host.machine, host });
    }
  }
  return { claimed, sheetless };
}

/**
 * Deepest presence claims each repository first so nested declarations appear once;
 * `host` is null when the machine declared nothing or is disconnected.
 * @param {Project | null | undefined} project
 * @param {Machine[] | null | undefined} machines
 */
export function projectMachines(project, machines) {
  const presences = (project && project.presences) || [];
  const byMachine = new Map((machines || []).map((host) => [host.machine, host]));
  const shown = new Set();
  const deepestFirst = presences.map((presence, rank) => ({ presence, rank }))
    .sort((a, b) => folder(b.presence.path).length - folder(a.presence.path).length);
  const entries = deepestFirst.map(({ presence, rank }) => {
    const host = byMachine.get(presence.machine) || null;
    const repositories = ((host && host.repositories) || []).filter((d) => {
      const id = sheetlessId(presence.machine, d.key);
      if (shown.has(id) || !repositoryMeetsPresence(d, presence.path)) return false;
      shown.add(id);
      return true;
    });
    const online = typeof presence.machine_online === 'boolean'
      ? presence.machine_online
      : Boolean(host && host.connector && host.connector.alive);
    return { machine: presence.machine, path: presence.path, role: presence.role || '',
      archived: !!presence.archived_at, online, measured: presence.measured || null, host, repositories, rank };
  });
  return entries.sort((a, b) => a.rank - b.rank).map(({ rank, ...entry }) => entry);
}

const MEASURED_CATEGORIES = /** @type {const} */ ([
  'systemd_units',
  'timers',
  'k3s_namespaces',
  'ports',
  'domains',
]);

/**
 * @param {Partial<import('../../../tests/front/types/api.generated.js').Apiv3MeasuredPresence> | null | undefined} measured
 */
export function measuredPresenceRows(measured) {
  if (!measured || typeof measured !== 'object') return [];
  /** @type {{kind: string, values: string[]}[]} */
  const rows = [];
  for (const kind of MEASURED_CATEGORIES) {
    const vals = (measured[kind] || []).filter(Boolean);
    if (vals.length > 0) rows.push({ kind, values: vals });
  }
  return rows;
}
