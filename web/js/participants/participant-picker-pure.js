// @ts-check

import { tp } from '../i18n/i18n-pure.js';
import { chosenModelLabel, regroupModelsByBase } from '../machines/machines-pure.js';
import { offerModelSubscription } from './agent-address-pure.js';
import { launchRefusalText } from './spawn-refusal-pure.js';

/** @typedef {import('../../../tests/front/types/api.generated.js').UiLaunchOfferJSON} ServedOffer */
/** @typedef {ServedOffer['repository_details'] extends (infer R)[] | null ? R : never} ServedRepo */

/**
 * Drops legacy fields never sent by launch routes (#2086).
 * @typedef {Omit<ServedOffer, 'repository_details'> & { deprecated?: boolean,
 *   repository_details: ServedRepo[] | null }} LaunchOffer
 */

/**
 * @typedef {object} PickedFolder
 * @property {string} path
 * @property {boolean} [to_approve]
 * @property {boolean} [repository]
 */

/**
 * @typedef {NonNullable<ReturnType<typeof import('../machines/machines-pure.js').approvalRequested>>} Approval
 */

/**
 * @typedef {object} Draft
 * @property {number} id
 * @property {string} machine
 * @property {string} tool
 * @property {string} repo
 * @property {PickedFolder | null} folder
 * @property {string} role
 * @property {string} brief
 * @property {string} model
 * @property {string | null} modelKey `machine|tool` the model was chosen for.
 * @property {string} level
 * @property {string} effort
 * @property {string | null} effortKey `machine|tool` the effort was chosen for.
 * @property {boolean} touched
 */

/**
 * @typedef {object} Line
 * @property {number} id
 * @property {'existante' | 'poste' | 'nouvelle'} state
 * @property {string} machine
 * @property {string} tool
 * @property {string} role
 * @property {string} [repo]
 * @property {PickedFolder | null} [folder]
 * @property {string} [brief]
 * @property {string} [model]
 * @property {string | null} [modelKey]
 * @property {string} [level]
 * @property {string} [effort]
 * @property {string | null} [effortKey]
 * @property {string} [title]
 * @property {string} [ref]
 * @property {CandidateRow} [c]
 * @property {string | null} [error]
 * @property {Approval | null} [approval]
 * @property {string | null} [exhausted]
 * @property {boolean} [open]
 */

/**
 * @typedef {object} CandidateRow
 * @property {string | null} [agent_type]
 * @property {string} [name]
 * @property {string} [handle]
 * @property {string} [display_name]
 * @property {string | null} [session_role]
 * @property {string} [session_code]
 * @property {string} [machine]
 * @property {string} [repo]
 */

/**
 * @typedef {Record<string, unknown> & { machine: string, tool: string, repository?: string,
 *   folder?: string, role: string, brief: string | null }} LaunchBody
 */

/**
 * @typedef {object} LaunchRequest
 * @property {string[]} participants the agents at their post, to add to the thread
 * @property {{ line: number, ref: string }[]} entries
 * @property {{ line: number, body: LaunchBody, resume: Partial<Line> }[]} launches
 */

/**
 * @typedef {object} ModelGroup
 * @property {string} base
 * @property {string} libelle
 * @property {string} defaultId
 * @property {boolean} [defaut]
 * @property {boolean} [estAgora]
 * @property {{ benchmark?: string, description?: string, cost?: string } | null} [fiche]
 * @property {{ niveau: string, id: string }[]} efforts
 */

export const fold = (/** @type {unknown} */ v) => String(v || '').normalize('NFD').replace(/\p{M}/gu, '').toLowerCase();

/**
 * @param {{ status?: number, body?: { error?: string, why?: unknown } | null } | null | undefined} err
 * @returns {{ why: string } | null}
 */
export function exhaustedRefusal(err) {
  const b = err && err.body;
  if (!err || err.status !== 409 || !b || b.error !== 'account_exhausted') return null;
  return { why: launchRefusalText(err) || (typeof b.why === 'string' ? b.why : '') };
}

// Agents added at their post carry no role or model (those belong to launched sessions, not threads).
/**
 * @param {Line[]} list
 * @param {{ launchBody: (l: Line) => LaunchBody, autoRole: (l: Line) => string }} deps
 * @returns {LaunchRequest}
 */
export function launchRequest(list, { launchBody, autoRole }) {
  /** @type {LaunchRequest} */
  const out = { participants: [], entries: [], launches: [] };
  for (const l of list) {
    if (l.state === 'nouvelle') {
      const role = autoRole(l);
      out.launches.push({
        line: l.id,
        body: launchBody(l),
        resume: {
          state: 'nouvelle', machine: l.machine, tool: l.tool, repo: l.repo,
          folder: l.folder, role, brief: l.brief, model: l.model,
          modelKey: l.modelKey, level: l.level, effort: l.effort, effortKey: l.effortKey,
          exhausted: l.exhausted || null,
        },
      });
      continue;
    }
    const ref = /** @type {string} */ (l.ref); // only a new session has no reference
    out.participants.push(ref);
    out.entries.push({ line: l.id, ref });
  }
  return out;
}

/**
 * @typedef {object} ModelOption
 * @property {string} id '' for the default of the tool.
 * @property {string} libelle
 * @property {string | null} subtitle
 * @property {boolean} [defaut]
 * @property {string} title
 */

/**
 * @param {Partial<LaunchOffer>} offer
 * @param {{ id: string }[]} catalog `modelCatalog` of the offer.
 * @param {string} query
 * @returns {{ lines: ModelOption[], reste: number, total: number }}
 */
export function modelOptions(offer, catalog, query) {
  const req = fold(query || '').trim();
  const multiAcc = (offer.accounts || []).length > 1;
  const groups = /** @type {ModelGroup[]} */ (regroupModelsByBase(catalog));
  const filters = req
    ? groups.filter((g) => [g.libelle, g.base, g.defaultId, multiAcc ? offerModelSubscription(offer, g.defaultId) : '',
      g.fiche && g.fiche.benchmark, g.fiche && g.fiche.description, g.fiche && g.fiche.cost]
      .some((v) => v && fold(v).includes(req)))
    : groups;
  /** @type {ModelOption[]} */
  const out = req ? [] : [{
    id: '', libelle: chosenModelLabel(catalog, ''), subtitle: null, defaut: true,
    title: tp('cp.tool_default_model'),
  }];
  for (const g of filters.slice(0, 14)) {
    const f = g.fiche;
    const sub = multiAcc ? offerModelSubscription(offer, g.defaultId) : '';
    const subPart = sub ? ` · ${sub}` : '';
    const rep = f && f.benchmark ? ` · ${f.benchmark}` : '';
    const cost = f && f.cost ? ` · ${f.cost}` : '';
    const suffix = g.estAgora ? tp('cp.default_agora') : g.defaut ? tp('cp.default_tool') : '';
    const nbEff = g.efforts.length ? ` (${g.efforts.map((e) => e.niveau).join('/')})` : '';
    out.push({
      id: g.defaultId,
      defaut: g.defaut || g.estAgora,
      title: f && f.description ? `${g.defaultId} — ${f.description}` : g.defaultId,
      libelle: `${g.libelle}${subPart}${rep}${cost}${nbEff}${suffix}`,
      subtitle: f && f.description ? f.description : null,
    });
  }
  return { lines: out, reste: Math.max(0, filters.length - 14), total: filters.length };
}
