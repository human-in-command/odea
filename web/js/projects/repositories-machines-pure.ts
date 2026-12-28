export type Project = import('./repositories-pure.ts').Project;
export type Machine = import('./repositories-pure.ts').Machine;
export type SheetlessRepository = import('./repositories-pure.ts').SheetlessRepository;

const folder = (filePath: string | null | undefined) => String(filePath || '').trim().replace(/\\/g, '/').replace(/\/+$/, '').toLowerCase();

/** Case-insensitive folder containment matching server session-to-project routing. */
export function repositoryMeetsPresence(d: {key?: string, path?: string} | null | undefined, presencePath: string | null | undefined) {
  const a = folder(d && (d.key || d.path));
  const b = folder(presencePath);
  if (!a || !b) return false;
  return a === b || a.startsWith(b + '/') || b.startsWith(a + '/');
}

export const sheetlessId = (machine: string, key: string) => `${machine}|${key}`;

export function placeRepositories(projects: Project[] | null | undefined, machines: Machine[] | null | undefined) {
  const claimed: Map<string, Project> = new Map();
  const sheetless: SheetlessRepository[] = [];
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
 */
export function projectMachines(project: Project | null | undefined, machines: Machine[] | null | undefined) {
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

const MEASURED_CATEGORIES = (([
  'systemd_units',
  'timers',
  'k3s_namespaces',
  'ports',
  'domains',
]) as const);

export function measuredPresenceRows(measured: Partial<import('../../../tests/front/types/api.generated.js').Apiv3MeasuredPresence> | null | undefined) {
  if (!measured || typeof measured !== 'object') return [];
  const rows: {kind: string, values: string[]}[] = [];
  for (const kind of MEASURED_CATEGORIES) {
    const vals = (measured[kind] || []).filter(Boolean);
    if (vals.length > 0) rows.push({ kind, values: vals });
  }
  return rows;
}
