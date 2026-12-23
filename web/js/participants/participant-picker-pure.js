// @ts-check
/*
 * Odea v2 — participant-picker-pure.js: the objects of the participant picker modal
 * (launch draft, chosen line, launch offer) and the calculations made on them: the request
 * built from the chosen lines, the options of the model selector and the server's
 * "subscription exhausted" refusal.
 *
 * Pure logic: neither DOM nor network.
 */

import { tp } from '../i18n/i18n-pure.js';
import { chosenModelLabel, creationModel, regroupModelsByBase } from '../machines/machines-pure.js';
import { offerModelSubscription } from './agent-address-pure.js';
import { launchRefusalText } from './spawn-refusal-pure.js';

/** @typedef {import('../../../tests/front/types/api.generated.js').UiLaunchOfferJSON} ServedOffer */
/** @typedef {ServedOffer['repository_details'] extends (infer R)[] | null ? R : never} ServedRepo */

/**
 * A launch offer as the picker reads it. `agora_model`, `model_descriptions`, `roots` and
 * the `to_approve`, `source` and `missing` of a repository are read by the screen but are not
 * sent by the launch routes today: optional until the server or the screen is changed.
 * @typedef {Omit<ServedOffer, 'repository_details'> & { agora_model?: string,
 *   model_descriptions?: Record<string, { rang?: number, rank?: number, benchmark?: string, description?: string,
 *     cost?: string, media?: string }>,
 *   roots?: string[], deprecated?: boolean,
 *   repository_details: (ServedRepo & { to_approve?: boolean, source?: string | null, missing?: boolean })[] | null }} LaunchOffer
 */

/**
 * A folder picked in the remote browser.
 * @typedef {object} PickedFolder
 * @property {string} path
 * @property {boolean} [to_approve]
 * @property {boolean} [repository]
 */

/**
 * The repository approval a launch refusal asks for.
 * @typedef {NonNullable<ReturnType<typeof import('../machines/machines-pure.js').approvalRequested>>} Approval
 */

/**
 * The launch being configured in the "Spawn" door.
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
 * A chosen line (a "Selected" chip): an existing session or person, an agent to launch at
 * its post, or a new session.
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
 * @property {() => void} [updateOffer]
 */

/**
 * What a candidate card keeps of the server row it was built from.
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
 * The body of `POST /api/v3/ui/threads/{thread_id}/launch`.
 * @typedef {Record<string, unknown> & { machine: string, tool: string, repository?: string,
 *   folder?: string, role: string, brief: string | null }} LaunchBody
 */

/**
 * @typedef {object} LaunchRequest
 * @property {string[]} participants
 * @property {Record<string, string>} roles
 * @property {Record<string, string>} modeles
 * @property {{ line: number, ref: string, role: string | null }[]} entries
 * @property {{ line: number, body: LaunchBody, resume: Partial<Line> }[]} launches
 */

/**
 * A model family of the selector, with its effort variants (`regroupModelsByBase`).
 * @typedef {object} ModelGroup
 * @property {string} base
 * @property {string} libelle
 * @property {string} idDefaut
 * @property {boolean} [defaut]
 * @property {boolean} [estAgora]
 * @property {{ benchmark?: string, description?: string, cost?: string } | null} [fiche]
 * @property {{ niveau: string, id: string }[]} efforts
 */

/** Accent-insensitive, case-insensitive fold used by the picker searches. */
export const fold = (/** @type {unknown} */ v) => String(v || '').normalize('NFD').replace(/\p{M}/gu, '').toLowerCase();

/**
 * The spawn or handoff refused because the targeted subscription is exhausted or
 * paused for quota (409 `account_exhausted`): `{why}` to offer launching anyway
 * with `confirm_exhausted: true`; null for any other refusal. `err`: the error
 * of `api()` (`status`, `body`).
 * @param {{ status?: number, body?: { error?: string, why?: unknown } | null } | null | undefined} err
 * @returns {{ why: string } | null}
 */
export function exhaustedRefusal(err) {
  const b = err && err.body;
  if (!err || err.status !== 409 || !b || b.error !== 'account_exhausted') return null;
  return { why: launchRefusalText(err) || (typeof b.why === 'string' ? b.why : '') };
}

/**
 * The request the chosen lines make: the people and agents to add (with their role and, for
 * an agent at its post, its model) and the new sessions to launch.
 * @param {Line[]} list
 * @param {{ offerOf: (l: Line) => LaunchOffer | null, launchBody: (l: Line) => LaunchBody,
 *   autoRole: (l: Line) => string }} deps
 * @returns {LaunchRequest}
 */
export function launchRequest(list, { offerOf, launchBody, autoRole }) {
  /** @type {LaunchRequest} */
  const out = { participants: [], roles: {}, modeles: {}, entries: [], launches: [] };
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
    const r = l.state === 'poste' && l.role.trim() ? l.role.trim() : null;
    if (r) out.roles[ref] = r;
    if (l.state === 'poste' && l.modelKey) {
      const o = offerOf(l);
      const m = creationModel(l.model, o ? o.models : undefined, o ? o.agora_model : undefined);
      if (m !== null) out.modeles[ref] = m;
    }
    out.entries.push({ line: l.id, ref, role: r });
  }
  return out;
}

/**
 * One option of the model selector.
 * @typedef {object} ModelOption
 * @property {string} id '' for the default of the tool.
 * @property {string} libelle
 * @property {string | null} subtitle
 * @property {boolean} [defaut]
 * @property {string} title
 */

/**
 * The options of the model selector for a search: the default of the tool (without a
 * search), then one line per model family, fourteen at most; `reste` counts the others.
 * @param {Partial<LaunchOffer>} offer
 * @param {{ id: string }[]} catalog `modelCatalog` of the offer.
 * @param {string | null} agora The default model of Odea for this tool.
 * @param {string} query
 * @returns {{ lines: ModelOption[], reste: number, total: number }}
 */
export function modelOptions(offer, catalog, agora, query) {
  const descriptionMap = offer.model_descriptions || null;
  const req = fold(query || '').trim();
  const multiAcc = (offer.accounts || []).length > 1;
  const groups = /** @type {ModelGroup[]} */ (regroupModelsByBase(catalog, agora, descriptionMap));
  const filters = req
    ? groups.filter((g) => [g.libelle, g.base, g.idDefaut, multiAcc ? offerModelSubscription(offer, g.idDefaut) : '',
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
    const sub = multiAcc ? offerModelSubscription(offer, g.idDefaut) : '';
    const subPart = sub ? ` · ${sub}` : '';
    const rep = f && f.benchmark ? ` · ${f.benchmark}` : '';
    const cost = f && f.cost ? ` · ${f.cost}` : '';
    const suffix = g.estAgora ? tp('cp.default_agora') : g.defaut ? tp('cp.default_tool') : '';
    const nbEff = g.efforts.length ? ` (${g.efforts.map((e) => e.niveau).join('/')})` : '';
    out.push({
      id: g.idDefaut,
      defaut: g.defaut || g.estAgora,
      title: f && f.description ? `${g.idDefaut} — ${f.description}` : g.idDefaut,
      libelle: `${g.libelle}${subPart}${rep}${cost}${nbEff}${suffix}`,
      subtitle: f && f.description ? f.description : null,
    });
  }
  return { lines: out, reste: Math.max(0, filters.length - 14), total: filters.length };
}
