// @ts-check

/**
 * @typedef {import('../../../tests/front/types/api.js').CapabilityDeclaration} CapabilityDeclaration
 */

/**
 * @typedef {object} SheetMachine
 * @property {string} [machine]
 * @property {Array.<{capabilities?: Record.<string, CapabilityDeclaration> | null}> | null} [sessions]
 * @property {Array.<{tool?: string, state?: string, capabilities?: Record.<string, CapabilityDeclaration> | null}> | null} [installations]
 */

/**
 * @typedef {object} Ability
 * @property {string} id
 * @property {string} subject
 * @property {string[]} caps
 * @property {string|null} name
 */

/**
 * @typedef {object} KnowHowRow
 * @property {string} id
 * @property {string} subject
 * @property {string|null} name
 * @property {string} answer
 * @property {string[]} except
 * @property {Array.<{machine: string, reason: string|null, code: string|null}>} unavailable
 * @property {Array.<{machine: string, reason: string|null, code: string|null}>} notApplicable
 */

import { noticeText, tp } from '../i18n/i18n-pure.js';
import { sessionTool } from './machines-board-pure.js';

export const TOOLS_PATH = '/machines/tools';
/** @param {string} tool @returns {string} */
export const toolPath = (tool) => `${TOOLS_PATH}/${encodeURIComponent(tool)}`;

/**
 * @param {string[]|null|undefined} segments
 * @returns {{tool: string}|{compare: boolean}|null}
 */
export function toolsTarget(segments) {
  const [head, tool] = segments || [];
  if (head !== 'tools') return null;
  if (!tool) return { compare: true };
  try { return { tool: decodeURIComponent(tool) }; } catch (e) { return { compare: true }; }
}

const CHOICE_TEXT = { '5m': '5 min', '1h': '1 h' };

/**
 * @param {import('../../../tests/front/types/api.generated.js').Apiv3CatalogPromptCache|null|undefined} cache
 * @returns {{text: string, source: string|null}}
 */
export function promptCacheLine(cache) {
  const setBy = cache && cache.set_by;
  const minutes = cache && cache.lifetime_minutes;
  const source = (cache && cache.source) || null;
  if (!setBy && !minutes) return { text: tp('machines.cache_unknown'), source };
  const choices = ((cache && cache.choices) || []).map((c) => CHOICE_TEXT[c]).join(' / ');
  const who = setBy === 'client'
    ? (choices ? tp('machines.cache_by_client_choices', { choices }) : tp('machines.cache_by_client'))
    : setBy === 'provider' ? tp('machines.cache_by_provider') : tp('machines.cache_by_unknown');
  const lifetime = minutes ? tp('machines.cache_minutes', { minutes }) : tp('machines.cache_minutes_unknown');
  return { text: tp('machines.cache_line', { who, lifetime }), source };
}

export const SUBJECTS = ['launch', 'talk', 'follow', 'plan', 'more'];

/** @type {Array.<[string, string, string[]]>} */
export const KNOW_HOW = [
  ['launch', 'launch', ['odea/host.session.spawn']],
  ['close', 'launch', ['odea/session.terminate']],
  ['find', 'launch', ['odea/host.sessions.list']],
  ['wake', 'talk', ['odea/session.wake.push']],
  ['permission', 'talk', ['odea/session.permission.answer']],
  ['effort', 'talk', ['odea/session.effort.set']],
  ['compact', 'talk', ['odea/session.compact.trigger']],
  ['state', 'follow', ['odea/session.busy.read', 'odea/session.activity.read']],
  ['memory', 'follow', ['odea/session.context.read']],
  ['model', 'follow', ['odea/session.model.read']],
  ['usage', 'follow', ['odea/session.tokens.read']],
  ['models', 'plan', ['odea/host.models.list']],
];

// Machine-level (host.fs.browse) and subscription-level (account.quota.read) capabilities belong elsewhere.
const OUT_OF_TOOL_SCOPE = new Set(['odea/host.fs.browse', 'odea/account.quota.read']);

// Hidden while 0 adapters declare them yes; reappear automatically when any does.
const HIDE_WHEN_ALL_ABSENT = new Set(['compact']);

/** @param {string} id @returns {string} */
const subjectOf = (id) => {
  const name = id.split('/').pop() || '';
  if (name.startsWith('host.')) return 'launch';
  if (name.startsWith('account.')) return 'plan';
  if (!name.startsWith('session.')) return 'more';
  return name.endsWith('.read') ? 'follow' : 'talk';
};

/** @param {string} id @returns {string} */
function plainName(id) {
  const words = (String(id).split('/').pop() || '').split(/[._-]+/).filter(Boolean).join(' ');
  return words.charAt(0).toUpperCase() + words.slice(1);
}

// Legacy fallback only when structured kind is absent (older server/connector payloads).
const LEGACY_NOT_A_REFUSAL = /^(not declared|session has ended|no account attached|tool (detected|excluded))\b/;

/** @type {Record<string, number>} */
const STATUS_RANK = { yes: 4, unsupported: 3, unavailable: 2, not_applicable: 1, unseen: 0 };

/**
 * @param {CapabilityDeclaration|null|undefined} entry
 * @returns {{status: string, reason: string|null, code: string|null}}
 */
export function classifyCapability(entry) {
  if (!entry || typeof entry !== 'object') return { status: 'unseen', reason: null, code: null };
  const reason = entry.reason ? String(entry.reason) : null;
  const code = entry.reason_code ? String(entry.reason_code) : null;
  if (entry.kind === 'yes') return { status: 'yes', reason: null, code: null };
  if (entry.kind === 'unsupported') return { status: 'unsupported', reason, code };
  if (entry.kind === 'unavailable') return { status: 'unavailable', reason, code };
  if (entry.kind === 'not_applicable') return { status: 'not_applicable', reason, code };
  if (entry.state === 'yes') return { status: 'yes', reason: null, code: null };
  if (entry.state === 'no') {
    return LEGACY_NOT_A_REFUSAL.test(reason || '')
      ? { status: 'unseen', reason: null, code: null }
      : { status: 'unsupported', reason, code };
  }
  return { status: 'unseen', reason: null, code: null };
}

/**
 * @typedef {{status: string, reason: string | null, code: string | null}} CapResult
 */
/** @param {CapResult[]} results @returns {CapResult} */
function strongestResult(results) {
  /** @type {CapResult} */
  let best = { status: 'unseen', reason: null, code: null };
  for (const r of results) {
    const rank = STATUS_RANK[r.status] || 0;
    const bestRank = STATUS_RANK[best.status] || 0;
    if (rank > bestRank || (rank === bestRank && !best.reason && !best.code && (r.reason || r.code))) best = r;
  }
  return best;
}

/** @param {SheetMachine[] | null | undefined} machines @param {string[]} capIds @returns {boolean} */
function anyCapabilityYes(machines, capIds) {
  for (const p of machines || []) {
    const sources = [
      ...(p.sessions || []),
      ...((p.installations || []).filter((i) => i && i.state !== 'absent' && i.state !== 'removed')),
    ];
    for (const src of sources) {
      const caps = src && src.capabilities;
      if (!caps) continue;
      for (const cid of capIds) {
        if (classifyCapability(caps[cid]).status === 'yes') return true;
      }
    }
  }
  return false;
}

/** @param {SheetMachine[]|null} machines @returns {Ability[]} */
export function abilities(machines) {
  /** @type {Ability[]} */
  const allKnown = KNOW_HOW.map(([id, subject, caps]) => ({ id, subject, caps, name: null }));
  const knownCaps = new Set([...allKnown.flatMap((a) => a.caps), ...OUT_OF_TOOL_SCOPE]);
  const out = allKnown.filter((a) => !HIDE_WHEN_ALL_ABSENT.has(a.id) || anyCapabilityYes(machines, a.caps));
  /** @type {Set<string>} */
  const extra = new Set();
  for (const p of machines || []) {
    for (const x of [...(p.sessions || []), ...((p.installations || []).filter((i) => i && i.state !== 'absent' && i.state !== 'removed'))]) {
      for (const id of Object.keys((x && x.capabilities) || {})) if (!knownCaps.has(id)) extra.add(id);
    }
  }
  for (const id of [...extra].sort()) out.push({ id, subject: subjectOf(id), caps: [id], name: plainName(id) });
  return out.sort((a, b) => SUBJECTS.indexOf(a.subject) - SUBJECTS.indexOf(b.subject));
}

/**
 * @param {string} tool
 * @param {SheetMachine[]|null} machines
 * @param {Ability[]} [list]
 * @returns {KnowHowRow[]}
 */
export function knowHow(tool, machines, list = abilities(machines)) {
  const heard = (machines || []).map((p) => {
    const voices = [
      ...(p.sessions || []).filter((s) => sessionTool(s) === tool).map((s) => s.capabilities || {}),
      ...(p.installations || []).filter((i) => i.tool === tool && i.state !== 'absent' && i.state !== 'removed').map((i) => i.capabilities || {}),
    ];
    return { machine: p.machine || '', voices };
  }).filter((x) => x.voices.length);

  return list.map(({ id, subject, caps, name }) => {
    const byMachine = heard.map((x) => {
      const res = strongestResult(x.voices.flatMap((v) => caps.map((c) => classifyCapability(v[c]))));
      return { machine: x.machine, status: res.status, reason: res.reason, code: res.code };
    });
    const yesM = byMachine.filter((x) => x.status === 'yes');
    const unsupM = byMachine.filter((x) => x.status === 'unsupported');
    const unavailM = byMachine.filter((x) => x.status === 'unavailable').map((x) => ({ machine: x.machine, reason: x.reason, code: x.code }));
    const naM = byMachine.filter((x) => x.status === 'not_applicable').map((x) => ({ machine: x.machine, reason: x.reason, code: x.code }));

    if (yesM.length || unsupM.length) {
      const answer = yesM.length * 2 >= (yesM.length + unsupM.length) ? 'yes' : 'unsupported';
      const except = (answer === 'yes' ? unsupM : yesM).map((x) => x.machine);
      return { id, subject, name, answer, except, unavailable: unavailM, notApplicable: naM };
    }
    if (unavailM.length) {
      return { id, subject, name, answer: 'unavailable', except: [], unavailable: unavailM, notApplicable: naM };
    }
    if (naM.length) {
      return { id, subject, name, answer: 'not_applicable', except: [], unavailable: [], notApplicable: naM };
    }
    return { id, subject, name, answer: 'unseen', except: [], unavailable: [], notApplicable: [] };
  });
}

const FEW = 4;

/**
 * not_applicable and unavailable are never counted as lacks.
 * @param {KnowHowRow[]|null} know
 * @returns {{kind: string, yes: number, no: number, unsupported: number, unavailable: number, notApplicable: number, unseen: number, total: number}}
 */
export function verdict(know) {
  /** @param {string} a */
  const n = (a) => (know || []).filter((k) => k.answer === a).length;
  const yes = n('yes');
  const unsupported = n('unsupported');
  const unavailable = n('unavailable');
  const notApplicable = n('not_applicable');
  const unseen = n('unseen');
  const total = Math.max(0, (know || []).length - notApplicable);
  const kind = !yes ? 'none' : unseen ? 'seen' : !unsupported ? 'all' : unsupported <= FEW && unsupported < yes ? 'but' : 'some';
  return { kind, yes, no: unsupported, unsupported, unavailable, notApplicable, unseen, total };
}

/**
 * @template {{subject: string, answer?: string | null}} T
 * @param {T[]|null} know
 * @param {string|null} [answer]
 * @returns {Array.<{subject: string, items: T[]}>}
 */
export function bySubject(know, answer = null) {
  return SUBJECTS.map((subject) => ({ subject, items: (know || []).filter((k) => k.subject === subject && (!answer || k.answer === answer)) }))
    .filter((g) => g.items.length);
}

/** @param {string|null|undefined} v @returns {string} */
export const shortVersion = (v) => String(v || '').replace(/-[0-9a-f]{6,}$/, '');

/**
 * @param {string[]|null} tools
 * @param {SheetMachine[]|null} machines
 * @returns {Array.<{id: string, subject: string, name: string|null, answers: Map.<string, string>, details: Map.<string, object>, differs: boolean, hasMissing: boolean}>}
 */
export function compareRows(tools, machines) {
  const list = abilities(machines);
  /** @type {Array.<[string, KnowHowRow[]]>} */
  const all = (tools || []).map((t) => [t, knowHow(t, machines, list)]);
  return list.map(({ id, subject, name }, i) => {
    const answers = new Map(all.map(([t, know]) => [t, know[i].answer]));
    const details = new Map(all.map(([t, know]) => [t, {
      answer: know[i].answer,
      except: know[i].except,
      unavailable: know[i].unavailable,
      notApplicable: know[i].notApplicable,
    }]));
    const said = new Set(answers.values());
    return {
      id,
      subject,
      name,
      answers,
      details,
      differs: said.has('yes') && said.has('unsupported'),
      hasMissing: said.has('unsupported'),
    };
  });
}

/** One machine's entry of a status: the machine, its reason code and its reason. @typedef {{machine?: string, code?: string | null, reason?: string | null}} StatusEntry */
/** @param {StatusEntry[] | null | undefined} entries */
export function formatUnavailableEntries(entries) {
  return (entries || []).map((u) => {
    const why = noticeText(u.code, u.reason);
    return why ? `${u.machine} : ${why}` : u.machine;
  }).join(' · ');
}

/** @param {StatusEntry[] | null | undefined} entries */
export function formatNaEntries(entries) {
  const reasons = [...new Set((entries || []).map((u) => noticeText(u.code, u.reason)).filter(Boolean))];
  return reasons.join(' · ');
}
