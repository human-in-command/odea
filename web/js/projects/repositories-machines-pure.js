// @ts-check
/*
 * Odea v2 — repositories-machines-pure.js:
 * projects and the machines they are on: which declared repository a presence meets, and the
 * measured state of a presence. Neither DOM nor network.
 */

/** @typedef {import('./repositories-pure.js').Project} Project */
/** @typedef {import('./repositories-pure.js').Machine} Machine */
/** @typedef {import('./repositories-pure.js').SheetlessRepository} SheetlessRepository */

// -- projects and their machines
// ----------------------------------------------------------------------------
//
// A project is on a machine through a declared presence (`presences[]`: the
// machine and the local path). The tools of a machine declare repositories
// (`GET /api/v3/machines`, `machines[].repositories[]`, each keyed by its local
// path). The approval of a project on a machine is the box of the repository
// its presence meets: the same folder, or one inside the other, as the server
// decides which project a session belongs to. A declared repository that no
// presence claims keeps a place of its own in the directory, without a sheet,
// so that its approval has somewhere to live.

/** @param {string | null | undefined} filePath */
const folder = (filePath) => String(filePath || '').trim().replace(/\\/g, '/').replace(/\/+$/, '').toLowerCase();

/**
 * `true` when the declared repository `d` (keyed by its path) and a presence
 * path are the same folder, or one is inside the other. Compared without case.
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
 * What tells a declared repository apart: its machine and its key.
 * @param {string} machine
 * @param {string} key
 */
export const sheetlessId = (machine, key) => `${machine}|${key}`;

/**
 * Where each repository the machines declare stands in the directory.
 * `claimed`: `"machine|key"` -> the first project whose active presence it
 * meets. `sheetless`: the ones no project claims, each as served plus `machine`
 * and `host` (its machine, for the state of its connector), in the order of the
 * machines and of their repositories.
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
 * The machines of a project and, on each, the declared repositories its
 * presence meets (the deepest presence claims first: a project declared both at
 * the root of a folder and in a sub-folder shows each repository once). One
 * entry per presence, in the order served: `{machine, path, role, archived,
 * host, repositories}`. `host` is null when the machine declared nothing (or
 * is not connected): nothing to approve there.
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
 * Extracts non-empty measured presence rows `{ kind, values }` in display order.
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
