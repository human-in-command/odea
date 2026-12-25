// @ts-check

import { tp } from '../i18n/i18n-pure.js';

/**
 * @typedef {object} RepoIn
 * @property {string | null} [key]
 * @property {string | null} [path]
 * @property {string | null} [name]
 * @property {string | null} [state]
 * @property {boolean} [checked]
 * @property {boolean} [declared]
 * @property {string | null} [under_root]
 * @property {string[] | null} [tools]
 * @property {boolean} [missing]
 * @property {boolean} [ignored]
 * @property {boolean} [to_approve]
 */

/**
 * @typedef {object} RootIn
 * @property {string | null} [path]
 * @property {string | null} [state]
 * @property {boolean} [trust_new]
 */

/**
 * @typedef {object} RefusalError
 * @property {number} [status]
 * @property {{error?: string, why?: unknown, details?: unknown} | null} [body]
 */

/**
 * @typedef {object} RepoGroup
 * @property {RootIn | null} racine
 * @property {RepoIn[]} aApprouver
 * @property {RepoIn[]} approuves
 * @property {RepoIn[]} ignores
 * @property {RepoIn[]} depots
 */

// Box is authoritative: unchecking a repo under a trusted root excludes it so the root no longer approves it.
const RE_READER = /^[A-Za-z]:/;
/**
 * @param {string | null | undefined} filePath
 * @returns {string}
 */
function comparable(filePath) {
  let c = String(filePath || '');
  if (RE_READER.test(c)) c = c.replace(/\//g, '\\').toLowerCase();
  while (c.length > 1 && /[\\/]$/.test(c) && !/^[a-z]:\\$/.test(c)) c = c.slice(0, -1);
  return c;
}

/**
 * @param {string | null | undefined} filePath
 * @param {Array<string | null | undefined> | null | undefined} roots
 * @returns {string | null}
 */
export function underRoot(filePath, roots) {
  const c = comparable(filePath);
  if (!c) return null;
  /** @type {string | null} */
  let better = null;
  for (const r of roots || []) {
    const k = comparable(r);
    if (!k) continue;
    const separator = RE_READER.test(k) ? '\\' : '/';
    const within = c === k || c.startsWith(k.endsWith(separator) ? k : k + separator);
    if (within && (!better || k.length > comparable(better).length)) better = r ?? null;
  }
  return better;
}

/**
 * @param {RootIn[] | null | undefined} roots
 * @returns {string[]}
 */
export function trustedRoots(roots) {
  return (roots || []).filter((r) => r && r.state === 'confirmed' && r.trust_new)
    .flatMap((r) => (r.path ? [r.path] : []));
}

/**
 * @param {RepoIn} d
 * @param {string[] | null | undefined} trust
 */
export function repoSlot(d, trust) {
  const checked = !!d.checked;
  const declare = d.declared !== false;
  const tools = (d.tools || []).join(', ') || tp('machines.the_tool');
  /** @type {[string, string] | null} */
  let tagLabel = null;
  /** @type {string | null} */
  let note = null;
  /** @type {string} */
  let help;
  if (checked && d.under_root) {
    note = tp('machines.depot_by_root', { racine: d.under_root });
    help = tp('machines.depot_by_root_tip', { racine: d.under_root, outils: tools });
  } else if (checked) {
    help = tp('machines.depot_checked_tip', { outils: tools });
  } else if (d.state === 'excluded') {
    tagLabel = [tp('machines.depot_unchecked'), 'faint'];
    const r = underRoot(d.key || d.path, trust);
    if (r) note = tp('machines.depot_excluded_from_root', { racine: r });
    help = tp('machines.depot_unchecked_tip', { outils: tools, malgre: r ? tp('machines.depot_despite_root', { racine: r }) : '' });
  } else {
    tagLabel = declare ? [tp('machines.depot_to_approve'), 'nonoff'] : null;
    help = tp('machines.depot_unapproved_tip');
  }
  if (d.missing) {
    return { coche: checked, vers: checked ? 'excluded' : 'confirmed', classe: 'manquant', etiquette: null,
      note: tp('machines.missing_note'),
      aide: tp('machines.missing_tip') };
  }
  if (!declare) {
    tagLabel = [tp('machines.depot_no_longer'), 'faint'];
    help += tp('machines.depot_no_longer_more');
  }
  const cssClass = !declare || d.state === 'excluded' ? 'exclu' : (checked ? '' : 'a-confirmer');
  return { coche: checked, vers: checked ? 'excluded' : 'confirmed', classe: cssClass, etiquette: tagLabel, note, aide: help };
}

/**
 * @param {RefusalError | null | undefined} err
 * @param {{machine?: string | null, repository?: string | null, folder?: string | null} | null | undefined} body
 * @returns {string | null}
 */
export function missingRefusal(err, body) {
  const b = err && err.body;
  if (!err || err.status !== 409 || !b || b.error !== 'depot_manquant') return null;
  const c = body || {};
  const key = typeof b.why === 'string' ? (/le dépôt (.+?) est coché sur/.exec(b.why) || [])[1] : null;
  const what = c.repository ? tp('machines.missing_repo_named', { depot: c.repository })
    : c.folder ? tp('machines.missing_repo_folder', { dossier: c.folder })
      : key ? tp('machines.missing_repo_key', { depot: key }) : tp('machines.missing_repo_this');
  return tp('machines.missing_repo_msg', { quoi: what,
    machine: c.machine ? tp('machines.missing_on_machine', { machine: c.machine }) : '' });
}

/**
 * @param {RootIn | null | undefined} r
 */
export function rootOption(r) {
  if (!r || r.state !== 'confirmed') return null;
  const checked = !!r.trust_new;
  return { coche: checked, vers: checked ? 'excluded' : 'confirmed',
    libelle: tp('machines.trust_new'),
    note: checked ? tp('machines.trust_new_note') : null,
    aide: tp('machines.trust_new_tip', { racine: r.path }) };
}

/**
 * @param {RepoIn[] | null | undefined} repos
 * @param {RootIn[] | null | undefined} roots
 * @returns {RepoGroup[]}
 */
export function repoGroups(repos, roots) {
  /** @param {RootIn | null | undefined} r @returns {r is RootIn & {path: string}} */
  const hasPath = (r) => !!r && !!r.path && r.state !== 'absent';
  const rs = (roots || []).filter(hasPath);
  /** @type {Map<string, RepoIn[]>} */
  const par = new Map();
  for (const r of rs) par.set(r.path, []);
  /** @type {RepoIn[]} */
  const outside = [];
  for (const d of repos || []) {
    const r = underRoot(d.key || d.path, rs.map((x) => x.path));
    const bucket = r === null ? outside : par.get(r);
    if (bucket) bucket.push(d);
  }
  /** @param {RepoIn} d */
  const relegated = (d) => d.declared === false && !d.missing;
  /** @param {RepoIn} a @param {RepoIn} b */
  const sortBy = (a, b) => Number(relegated(a)) - Number(relegated(b))
    || String(a.name).localeCompare(String(b.name), 'fr', { sensitivity: 'base' });
  /**
   * @param {RootIn | null} root
   * @param {RepoIn[]} l
   * @returns {RepoGroup}
   */
  const group = (root, l) => {
    /** @param {RepoIn} d */
    const ignored = (d) => !!d.ignored && !d.checked;
    /** @param {RepoIn} d */
    const pendingWait = (d) => d.declared !== false && !d.checked;
    const toApprove = l.filter((d) => !ignored(d) && pendingWait(d)).sort(sortBy);
    const approved = l.filter((d) => !ignored(d) && !pendingWait(d)).sort(sortBy);
    const ignoredOnes = l.filter(ignored).sort(sortBy);
    return { racine: root, aApprouver: toApprove, approuves: approved, ignores: ignoredOnes, depots: [...toApprove, ...approved] };
  };
  const out = rs.filter((r) => (par.get(r.path) || []).length || r.state === 'confirmed')
    .map((r) => group(r, par.get(r.path) || []));
  if (outside.length) out.push(group(null, outside));
  return out;
}

/**
 * @param {RefusalError | null | undefined} err
 */
export function approvalRequested(err) {
  const b = err && err.body;
  if (!err || err.status !== 409 || !b || b.error !== 'repository_needs_approval') return null;
  // body.details is typed unknown; launch-refusal shape is asserted here.
  const d = /** @type {import('../../../tests/front/types/api.generated.js').Apiv3LaunchRefusalDetails} */ (b.details || {});
  if (!d.machine_id || !d.key) return null;
  return { machine_id: d.machine_id, machine: d.machine, tool: d.tool || null, repository: d.repository || null, key: d.key,
    path: d.path || d.key };
}

/**
 * @param {{machine_id: string | number, key: string}} a
 */
export function approvalBody(a) {
  return { machine_id: a.machine_id, kind: 'repository', key: a.key, state: 'confirmed' };
}

/**
 * @param {string | null | undefined} filePath
 * @param {Array<{path?: string | null, to_approve?: boolean}> | null | undefined} details
 * @param {{to_approve?: boolean, repository?: boolean | string | null} | null | undefined} chosen
 * @returns {boolean | null}
 */
export function folderApproval(filePath, details, chosen) {
  const withIt = (details || []).filter((d) => d && d.path);
  const r = underRoot(filePath, withIt.map((d) => d.path));
  if (r !== null) {
    const found = withIt.find((d) => d.path === r);
    return !!(found && found.to_approve);
  }
  if (chosen && chosen.repository) return !!chosen.to_approve;
  return null;
}

// Neutral note because 409 offers to approve on launch.
export const toApproveNote = () => tp('machines.note_approve');
