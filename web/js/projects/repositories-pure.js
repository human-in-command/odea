// @ts-check
/*
 * Odea v2 — the user's interface, repositories-pure.js:
 * pure filtering, badge classification, form parsing and pre-flight formatting
 * for the Repositories ("Dépôts") panel. Neither DOM nor network.
 */

import { projectMachines } from './repositories-machines-pure.js';

/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3ProjectView} ProjectView */
/** @typedef {Partial<ProjectView>} Project what the helpers read of a project */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3MachineOverview} Machine */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3MachineRepository} MachineRepository */
/** @typedef {MachineRepository & {machine: string, host: Machine}} SheetlessRepository */
/** @typedef {{kind: string, referred_by: string[], score: number}} WhoHandlesMatch */
/** @typedef {(key: string, vars?: Record<string, unknown>) => string} Translate */
/** @typedef {(key: string, n: number) => string} TranslateCount */

export const FILTERS = ['all', 'active', 'to_review', 'stale', 'archived'];

/**
 * Returns true if `repo` matches the selected filter chip.
 * @param {Project | null | undefined} repo
 * @param {string} filter
 * @returns {boolean}
 */
export function matchesFilter(repo, filter) {
  if (!repo) return false;
  switch (filter) {
    case 'active':
      return repo.status === 'active';
    case 'to_review':
      return repo.mark === 'to_review' || repo.mark === 'disputed' || repo.current_version === 0;
    case 'stale':
      return Boolean(repo.stale) && repo.status === 'active';
    case 'archived':
      return repo.status === 'archived';
    case 'all':
    default:
      return repo.status !== 'archived';
  }
}

/**
 * Activity score of a repository (top-level or nested under `activity`).
 * @param {Project | null | undefined} repo
 */
export function repoActivityScore(repo) {
  if (!repo) return 0;
  if (typeof repo.activity_score === 'number') return repo.activity_score;
  if (repo.activity && typeof repo.activity.score === 'number') return repo.activity.score;
  return 0;
}

/**
 * Sorts repositories with active, highest-activity projects first.
 * @template {Project} P
 * @param {P[] | null | undefined} items
 * @returns {P[]}
 */
export function sortRepositoriesByActivity(items) {
  return [...(items || [])].sort((a, b) => {
    const sa = a && a.status === 'active' ? 0 : 1;
    const sb = b && b.status === 'active' ? 0 : 1;
    if (sa !== sb) return sa - sb;
    const scoreDiff = repoActivityScore(b) - repoActivityScore(a);
    if (scoreDiff !== 0) return scoreDiff;
    const la = (a && a.activity && a.activity.last_activity_at) || '';
    const lb = (b && b.activity && b.activity.last_activity_at) || '';
    if (la !== lb) return lb.localeCompare(la);
    return String((a && a.display_name) || '').toLowerCase()
      .localeCompare(String((b && b.display_name) || '').toLowerCase());
  });
}

/**
 * Extracts active machine presences with online/offline status for a project card.
 * @param {Project | null | undefined} repo
 * @param {Machine[] | null | undefined} machines
 */
export function cardMachines(repo, machines) {
  const byMachine = new Map((machines || []).map((host) => [host.machine, host]));
  const seen = new Set();
  /** @type {{machine: string, online: boolean, path: string, role: string}[]} */
  const out = [];
  for (const p of (repo && repo.presences) || []) {
    if (!p || p.archived_at || !p.machine || seen.has(p.machine)) continue;
    seen.add(p.machine);
    const host = byMachine.get(p.machine) || null;
    const online = typeof p.machine_online === 'boolean'
      ? p.machine_online
      : Boolean(host && host.connector && host.connector.alive);
    out.push({
      machine: p.machine,
      online,
      path: p.path || '',
      role: p.role || '',
    });
  }
  return out.sort((a, b) => {
    if (a.online !== b.online) return a.online ? -1 : 1;
    return a.machine.toLowerCase().localeCompare(b.machine.toLowerCase());
  });
}

/**
 * The machine signature of a project across the catalog: each machine it is on,
 * with its online state, sorted. Two projects with the same signature stand on the
 * same machines in the same state.
 * @param {Project} project
 * @param {Machine[] | null | undefined} machines
 * @returns {string}
 */
function machineSignature(project, machines) {
  return cardMachines(project, machines)
    .map((m) => `${m.machine.toLowerCase()}:${m.online ? 'online' : 'offline'}`)
    .sort()
    .join('\n');
}

/**
 * What the footer of a project card shows about its machines, as a list of
 * `{kind}` descriptors (`none`, `offline`, or `host` with `machine`, `online`, `path`):
 * - no machine at all: `none`;
 * - no machine online: a single `offline` warning, the one case that needs attention;
 * - every machine online and every project of the catalog on the same machines in the
 *   same state (`projects`): nothing, the chips would repeat on every card;
 * - otherwise one `host` chip per machine.
 * `projects` is the whole catalog (unfiltered); it defaults to the project alone.
 */
/**
 * @param {Project} project
 * @param {Machine[] | null | undefined} machines
 * @param {Project[]} [projects]
 * @returns {Array<{kind: string, machine?: string, online?: boolean, path?: string}>}
 */
export function cardMachineChips(project, machines, projects = [project]) {
  const hosts = cardMachines(project, machines);
  if (hosts.length === 0) return [{ kind: 'none' }];
  if (!hosts.some((host) => host.online)) return [{ kind: 'offline' }];
  const signature = machineSignature(project, machines);
  const uniform = (projects || []).every((p) => machineSignature(p, machines) === signature);
  if (uniform && hosts.every((host) => host.online)) return [];
  return hosts.map((host) => ({ kind: 'host', machine: host.machine, online: host.online, path: host.path }));
}

/**
 * Builds compact localized activity counters for a project card.
 * @param {Project | null | undefined} repo
 * @param {TranslateCount} tnFn
 */
export function formatActivitySummary(repo, tnFn) {
  const act = repo && repo.activity;
  if (!act) return '';
  const parts = [];
  if (act.live_sessions > 0) parts.push(tnFn('repos.activity_live', act.live_sessions));
  else if (act.recent_sessions > 0) parts.push(tnFn('repos.activity_sessions', act.recent_sessions));
  if (act.open_threads > 0) parts.push(tnFn('repos.activity_threads', act.open_threads));
  else if (act.recent_threads > 0) parts.push(tnFn('repos.activity_recent_threads', act.recent_threads));
  return parts.join(' · ');
}

/**
 * Filters and searches repositories in memory (preserving activity priority).
 * @template {Project} P
 * @param {P[] | null | undefined} items
 * @param {string} filter
 * @param {string} query
 * @returns {P[]}
 */
export function filterRepositories(items, filter, query) {
  const q = String(query || '').trim().toLowerCase();
  const filtered = (items || []).filter((r) => {
    if (!matchesFilter(r, filter)) return false;
    if (!q) return true;
    const sh = r.sheet;
    const hay = [
      r.display_name || '',
      (sh && sh.title) || '',
      (sh && sh.mission) || '',
      (sh && sh.purpose) || '',
      (sh && sh.project_key) || '',
      ...(r.active_agents || []).map((a) => a.handle),
      ...(r.presences || []).filter((p) => !p.archived_at).map((p) => p.machine),
    ].join(' ').toLowerCase();
    return hay.includes(q);
  });
  return sortRepositoriesByActivity(filtered);
}

/**
 * Merges server `who-handles` results with local repository filtering.
 * Projects matched by `who-handles` appear first in ranked order (`handles` >
 * `referred` > `out_of_scope`, activity-weighted), annotated with `_match`.
 * Remaining local matches (e.g. by machine name or agent handle) follow.
 * @template {Project} P
 * @param {P[] | null | undefined} items
 * @param {Partial<import('../../../tests/front/types/api.generated.js').Apiv3WhoHandlesResponse> | null | undefined} whResponse
 * @param {string} filter
 * @param {string} query
 * @returns {(P & {_match?: WhoHandlesMatch})[]}
 */
export function mergeWhoHandlesResults(items, whResponse, filter, query) {
  const q = String(query || '').trim();
  if (!q || !whResponse || !Array.isArray(whResponse.results) || whResponse.results.length === 0) {
    return filterRepositories(items, filter, query);
  }
  const byId = new Map((items || []).map((r) => [r.id, r]));
  const seen = new Set();
  /** @type {(P & {_match?: WhoHandlesMatch})[]} */
  const out = [];
  for (const hit of whResponse.results) {
    if (!hit) continue;
    const repo = byId.get(hit.repository_id);
    if (!repo || seen.has(repo.id) || !matchesFilter(repo, filter)) continue;
    seen.add(repo.id);
    out.push({
      ...repo,
      _match: {
        kind: hit.match_kind || 'handles',
        referred_by: Array.isArray(hit.referred_by) ? hit.referred_by : [],
        score: hit.score || 0,
      },
    });
  }
  for (const repo of filterRepositories(items, filter, query)) {
    if (!seen.has(repo.id)) {
      seen.add(repo.id);
      out.push(repo);
    }
  }
  return out;
}

/**
 * Computes `{ initialRepo, initialMachine }` prefill for opening a new thread
 * directly on a project. Picks the first online machine when available.
 * @param {Project | null | undefined} repo
 * @param {Machine[] | null | undefined} machines
 */
export function projectLaunchPrefill(repo, machines) {
  if (!repo) return { initialRepo: '', initialMachine: '' };
  const hosts = cardMachines(repo, machines);
  const preferred = hosts.find((host) => host.online) || hosts[0] || null;
  const entries = projectMachines(repo, machines);
  const matchingEntry = preferred
    ? entries.find((e) => e.machine === preferred.machine)
    : entries[0];
  const declaredName = matchingEntry
    && Array.isArray(matchingEntry.repositories)
    && matchingEntry.repositories[0]
    && matchingEntry.repositories[0].name;
  const fallbackName = String(repo.display_name || '').trim().split('/').filter(Boolean).pop() || '';
  return {
    initialRepo: String(declaredName || fallbackName || ''),
    initialMachine: preferred ? preferred.machine : '',
  };
}

/**
 * Counts items per filter chip.
 * @param {Project[] | null | undefined} items
 */
export function filterCounts(items) {
  const list = items || [];
  return {
    all: list.filter((r) => matchesFilter(r, 'all')).length,
    active: list.filter((r) => matchesFilter(r, 'active')).length,
    to_review: list.filter((r) => matchesFilter(r, 'to_review')).length,
    stale: list.filter((r) => matchesFilter(r, 'stale')).length,
    archived: list.filter((r) => matchesFilter(r, 'archived')).length,
  };
}

/**
 * Splits a multiline textarea into trimmed non-empty lines.
 * @param {string | null | undefined} text
 */
export function parseLines(text) {
  return String(text || '')
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter(Boolean);
}

/**
 * Formats a list of strings as one line per item.
 * @param {string[] | null | undefined} items
 */
export function joinLines(items) {
  return (items || []).filter(Boolean).join('\n');
}

/**
 * Parses `topic | target_display_name` lines into reference objects.
 * @param {string | null | undefined} text
 */
export function parseReferenceLines(text) {
  return parseLines(text).map((line) => {
    const idx = line.indexOf('|');
    if (idx < 0) return { topic: line, target_display_name: '', note: '' };
    return {
      topic: line.slice(0, idx).trim(),
      target_display_name: line.slice(idx + 1).trim(),
      note: '',
    };
  }).filter((r) => r.topic || r.target_display_name);
}

/**
 * Formats internal reference objects as `topic | target_display_name` lines.
 * @param {Partial<import('../../../tests/front/types/api.generated.js').Apiv3ReferenceEntry>[] | null | undefined} refs
 */
export function formatReferenceLines(refs) {
  return (refs || []).map((r) => {
    const topic = String((r && r.topic) || '').trim();
    const target = String((r && r.target_display_name) || '').trim();
    return target ? `${topic} | ${target}` : topic;
  }).filter(Boolean).join('\n');
}

/**
 * Returns the list of status badge descriptors `{ kind, tone }` for a repository.
 * @param {Project | null | undefined} repo
 */
export function repoBadges(repo) {
  if (!repo) return [];
  /** @type {{kind: string, tone: string}[]} */
  const out = [];
  if (repo.status === 'archived') out.push({ kind: 'archived', tone: 'muted' });
  if (repo.current_version === 0) out.push({ kind: 'no_sheet', tone: 'warn' });
  if (repo.mark === 'to_review') out.push({ kind: 'to_review', tone: 'bad' });
  if (repo.mark === 'disputed') out.push({ kind: 'disputed', tone: 'bad' });
  if (repo.stale && Number(repo.current_version) > 0 && repo.status === 'active') {
    out.push({ kind: 'stale', tone: 'warn' });
  }
  return out;
}

/**
 * Short title shown in list cards (title if set, otherwise display name).
 * @param {Project | null | undefined} repo
 */
export function cardHeading(repo) {
  if (!repo) return '';
  const title = repo.sheet && repo.sheet.title ? String(repo.sheet.title).trim() : '';
  return title || repo.display_name || '';
}

// Separators between a project's name and its tagline in a sheet title ("Name — what it is").
const HEADING_SEPARATORS = [' — ', ' – ', ' - ', ' : ', ': ', ' | '];

/**
 * The short name of a project card: the sheet title up to its first tagline separator
 * ("Source Matrix — Data analysis platform" gives "Source Matrix"); the whole heading when
 * there is none. The description already says the rest; the full title goes in the tooltip.
 * @param {Project | null | undefined} repo
 */
export function cardShortHeading(repo) {
  const full = cardHeading(repo);
  let cut = -1;
  for (const sep of HEADING_SEPARATORS) {
    const i = full.indexOf(sep);
    if (i > 0 && (cut < 0 || i < cut)) cut = i;
  }
  const short = cut > 0 ? full.slice(0, cut).trim() : full;
  return short || full;
}

const KNOWN_PF_KINDS = new Set([
  'agent_handle',
  'other_repository',
  'repository_key',
  'forge_host',
  'machine_name',
  'ip_address',
  'port',
  'path',
  'domain',
]);

const KNOWN_PF_FIELDS = new Set([
  'title',
  'mission',
  'purpose',
  'responsibilities',
  'what_to_ask',
  'out_of_scope',
]);

/**
 * Localizes a pre-flight field path such as `mission` or `out_of_scope[0]`.
 * @param {string | null | undefined} field
 * @param {Translate} tFn
 */
export function formatPreflightField(field, tFn) {
  const raw = String(field || '').trim();
  if (!raw) return '';
  const m = /^([a-z_]+)\[(\d+)\]$/.exec(raw);
  if (m && KNOWN_PF_FIELDS.has(m[1])) {
    return `${tFn(`repos.pf_field_${m[1]}`)} [${Number(m[2]) + 1}]`;
  }
  if (KNOWN_PF_FIELDS.has(raw)) {
    return tFn(`repos.pf_field_${raw}`);
  }
  return raw;
}

/**
 * Localizes a structured pre-flight issue `{ field, kind, matched, message, suggestion }`.
 * @param {Partial<import('../../../tests/front/types/api.generated.js').Apiv3PreflightIssue> | null | undefined} issue
 * @param {Translate} tFn
 */
export function formatPreflightIssue(issue, tFn) {
  if (!issue) return { field: '', message: '', suggestion: '' };
  const field = formatPreflightField(issue.field, tFn);
  const kind = String(issue.kind || '').trim();
  const matched = String(issue.matched || '').trim();
  if (!KNOWN_PF_KINDS.has(kind)) {
    return {
      field,
      message: String(issue.message || ''),
      suggestion: String(issue.suggestion || ''),
    };
  }
  let subKind = kind;
  if (kind === 'ip_address' && matched.toLowerCase() === 'localhost') {
    subKind = 'localhost';
  } else if (kind === 'domain' && /^https?:\/\//i.test(matched)) {
    subKind = 'url';
  }
  const vars = { matched };
  return {
    field,
    message: tFn(`repos.pf_msg_${subKind}`, vars),
    suggestion: tFn(`repos.pf_sug_${subKind}`, vars),
  };
}

/**
 * Localizes semicolon-separated server `mark_reason` messages in the active UI language.
 * @param {string | null | undefined} raw
 * @param {Translate} tFn
 * @param {TranslateCount} [tnFn]
 */
export function formatMarkReason(raw, tFn, tnFn) {
  const text = String(raw || '').trim();
  if (!text) return '';
  return text
    .split(';')
    .map((part) => {
      const s = part.trim();
      if (!s) return '';
      const pf = /^(\d+)\s+pre-flight issue\(s\) to reformulate$/i.exec(s);
      if (pf) {
        const n = Number(pf[1]);
        return tnFn ? tnFn('repos.mark_preflight', n) : tFn(n <= 1 ? 'repos.mark_preflight_one' : 'repos.mark_preflight_many', { n });
      }
      if (/^title must be written manually for a pro repository before external sharing$/i.test(s)) {
        return tFn('repos.mark_pro_title');
      }
      const rest = /^Restored from v(\d+) with (\d+) pre-flight issue\(s\) or empty title$/i.exec(s);
      if (rest) {
        return tFn('repos.mark_restored_issues', { v: Number(rest[1]), n: Number(rest[2]) });
      }
      return s;
    })
    .filter(Boolean)
    .join(' · ');
}

/**
 * The address of the sheet of the project `id`.
 * @param {number | string | undefined} id
 */
export const projectPath = (id) => `/projects/${id}`;

/**
 * The address of a project a machine declares without a sheet.
 * @param {string} machine
 * @param {string | null | undefined} key
 */
export function sheetlessPath(machine, key) {
  return `/projects/sans-fiche/${encodeURIComponent(machine)}/${encodeURIComponent(/** @type {string} */ (key))}`; // encodes any value as its text
}

/**
 * What the address of the Projects screen asks to open: `{id}` (the sheet of a
 * project), `{machine, key}` (a project without a sheet), or null (the list
 * alone). `segments`: the segments after `projects`.
 * @param {string[] | null | undefined} segments
 */
export function projectsTarget(segments) {
  const parts = segments || [];
  if (parts.length === 1 && /^\d+$/.test(parts[0])) return { id: Number(parts[0]) };
  if (parts[0] === 'sans-fiche' && parts.length === 3) {
    return { machine: decodeURIComponent(parts[1]), key: decodeURIComponent(parts[2]) };
  }
  return null;
}

/**
 * Formats one before/after value from a repository sheet diff for compact display.
 * @param {unknown} val
 * @param {string} [emptyLabel]
 */
export function formatDiffValue(val, emptyLabel = '(empty)') {
  if (val === null || val === undefined || val === '') return emptyLabel;
  if (Array.isArray(val)) {
    if (val.length === 0) return emptyLabel;
    return val.map((item) => {
      if (item && typeof item === 'object') {
        const topic = String(item.topic || '').trim();
        const target = String(item.target_display_name || '').trim();
        return target ? `${topic} → ${target}` : topic;
      }
      return String(item);
    }).join(' · ');
  }
  return String(val);
}

/**
 * Builds the localized summary line for a "For You" project sheet alert card.
 * @param {Partial<import('../../../tests/front/types/api.generated.js').ForYouProjectAlertJSON> | null | undefined} alert
 * @param {Translate} tFn
 */
export function formatProjectAlertSummary(alert, tFn) {
  if (!alert) return '';
  if (alert.kind === 'human_version_modified') {
    return tFn('pt.project_alert_human', {
      actor: alert.actor_label || 'agent',
      base: alert.base_version,
      new: alert.new_version,
    });
  }
  if (alert.kind === 'conflicting_edits') {
    return tFn('pt.project_alert_conflict', {
      base: alert.base_version,
      base_author: alert.base_author || 'agent',
      new: alert.new_version,
      new_author: alert.new_author || alert.actor_label || 'agent',
    });
  }
  return tFn('pt.project_alert_dispute', {
    actor: alert.actor_label || 'agent',
    reason: alert.reason || '—',
  });
}

/**
 * Returns the active repository mandate object, or null when none is active.
 * @param {Project | null | undefined} repo
 */
export function activeMandate(repo) {
  const m = repo && repo.mandate;
  if (!m || !m.active || !String(m.scope || '').trim()) return null;
  return m;
}

/**
 * Returns previously revoked mandates from `mandate_history` (newest first).
 * @param {Project | null | undefined} repo
 */
export function revokedMandates(repo) {
  const list = (repo && Array.isArray(repo.mandate_history)) ? repo.mandate_history : [];
  return list.filter((m) => m && !m.active);
}
