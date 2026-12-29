import type { Apiv3CapabilityEntry, Apiv3CatalogPromptCache } from '../../../tests/front/types/api.generated.js';

export type CapabilityDeclaration = {
  [K in 'kind' | 'state' | 'reason' | 'reason_code']?: Apiv3CapabilityEntry[K] | null;
};

export type SheetMachine = {
  machine?: string;
  sessions?: Array<{ capabilities?: Record<string, CapabilityDeclaration> | null }> | null;
  installations?: Array<{ tool?: string; state?: string; capabilities?: Record<string, CapabilityDeclaration> | null }> | null;
};

export type Ability = {
  id: string;
  subject: string;
  caps: string[];
  name: string | null;
};

export type KnowHowRow = {
  id: string;
  subject: string;
  name: string | null;
  answer: string;
  except: string[];
  unavailable: Array<{ machine: string; reason: string | null; code: string | null }>;
  notApplicable: Array<{ machine: string; reason: string | null; code: string | null }>;
};

import { noticeText, tp } from '../i18n/i18n-pure.ts';
import { sessionTool } from './machines-board-pure.ts';

export const TOOLS_PATH = '/machines/tools';
export const toolPath = (tool: string): string => `${TOOLS_PATH}/${encodeURIComponent(tool)}`;

export function toolsTarget(segments: string[] | null | undefined): { tool: string } | { compare: boolean } | null {
  const [head, tool] = segments || [];
  if (head !== 'tools') return null;
  if (!tool) return { compare: true };
  try { return { tool: decodeURIComponent(tool) }; } catch (e) { return { compare: true }; }
}

const CHOICE_TEXT: Record<string, string> = { '5m': '5 min', '1h': '1 h' };

export function promptCacheLine(cache: Apiv3CatalogPromptCache | null | undefined): { text: string; source: string | null } {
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

export const KNOW_HOW: Array<[string, string, string[]]> = [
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

const subjectOf = (id: string): string => {
  const name = id.split('/').pop() || '';
  if (name.startsWith('host.')) return 'launch';
  if (name.startsWith('account.')) return 'plan';
  if (!name.startsWith('session.')) return 'more';
  return name.endsWith('.read') ? 'follow' : 'talk';
};

function plainName(id: string): string {
  const words = (String(id).split('/').pop() || '').split(/[._-]+/).filter(Boolean).join(' ');
  return words.charAt(0).toUpperCase() + words.slice(1);
}

// Legacy fallback only when structured kind is absent (older server/connector payloads).
const LEGACY_NOT_A_REFUSAL = /^(not declared|session has ended|no account attached|tool (detected|excluded))\b/;

const STATUS_RANK: Record<string, number> = { yes: 4, unsupported: 3, unavailable: 2, not_applicable: 1, unseen: 0 };

export function classifyCapability(entry: CapabilityDeclaration | null | undefined): { status: string; reason: string | null; code: string | null } {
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

export type CapResult = { status: string; reason: string | null; code: string | null };
function strongestResult(results: CapResult[]): CapResult {
  let best: CapResult = { status: 'unseen', reason: null, code: null };
  for (const r of results) {
    const rank = STATUS_RANK[r.status] || 0;
    const bestRank = STATUS_RANK[best.status] || 0;
    if (rank > bestRank || (rank === bestRank && !best.reason && !best.code && (r.reason || r.code))) best = r;
  }
  return best;
}

function anyCapabilityYes(machines: SheetMachine[] | null | undefined, capIds: string[]): boolean {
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

export function abilities(machines: SheetMachine[] | null): Ability[] {
  const allKnown: Ability[] = KNOW_HOW.map(([id, subject, caps]) => ({ id, subject, caps, name: null }));
  const knownCaps = new Set([...allKnown.flatMap((a) => a.caps), ...OUT_OF_TOOL_SCOPE]);
  const out = allKnown.filter((a) => !HIDE_WHEN_ALL_ABSENT.has(a.id) || anyCapabilityYes(machines, a.caps));
  const extra: Set<string> = new Set();
  for (const p of machines || []) {
    for (const x of [...(p.sessions || []), ...((p.installations || []).filter((i) => i && i.state !== 'absent' && i.state !== 'removed'))]) {
      for (const id of Object.keys((x && x.capabilities) || {})) if (!knownCaps.has(id)) extra.add(id);
    }
  }
  for (const id of [...extra].sort()) out.push({ id, subject: subjectOf(id), caps: [id], name: plainName(id) });
  return out.sort((a, b) => SUBJECTS.indexOf(a.subject) - SUBJECTS.indexOf(b.subject));
}

export function knowHow(tool: string, machines: SheetMachine[] | null, list: Ability[] = abilities(machines)): KnowHowRow[] {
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
 */
export function verdict(know: KnowHowRow[] | null): { kind: string; yes: number; no: number; unsupported: number; unavailable: number; notApplicable: number; unseen: number; total: number } {
  const n = (a: string) => (know || []).filter((k) => k.answer === a).length;
  const yes = n('yes');
  const unsupported = n('unsupported');
  const unavailable = n('unavailable');
  const notApplicable = n('not_applicable');
  const unseen = n('unseen');
  const total = Math.max(0, (know || []).length - notApplicable);
  const kind = !yes ? 'none' : unseen ? 'seen' : !unsupported ? 'all' : unsupported <= FEW && unsupported < yes ? 'but' : 'some';
  return { kind, yes, no: unsupported, unsupported, unavailable, notApplicable, unseen, total };
}

export function bySubject<T extends { subject: string; answer?: string | null }>(know: T[] | null, answer: string | null = null): Array<{ subject: string; items: T[] }> {
  return SUBJECTS.map((subject) => ({ subject, items: (know || []).filter((k) => k.subject === subject && (!answer || k.answer === answer)) }))
    .filter((g) => g.items.length);
}

export const shortVersion = (v: string | null | undefined): string => String(v || '').replace(/-[0-9a-f]{6,}$/, '');

export function compareRows(tools: string[] | null, machines: SheetMachine[] | null): Array<{ id: string; subject: string; name: string | null; answers: Map<string, string>; details: Map<string, object>; differs: boolean; hasMissing: boolean }> {
  const list = abilities(machines);
  const all: Array<[string, KnowHowRow[]]> = (tools || []).map((t) => [t, knowHow(t, machines, list)]);
  return list.map(({ id, subject, name }, i) => {
    const answers = new Map<string, string>(all.map(([t, know]) => [t, know[i].answer]));
    const details = new Map<string, object>(all.map(([t, know]) => [t, {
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

/** One machine's entry of a status: the machine, its reason code and its reason. */
export type StatusEntry = { machine?: string; code?: string | null; reason?: string | null };
export function formatUnavailableEntries(entries: StatusEntry[] | null | undefined) {
  return (entries || []).map((u) => {
    const why = noticeText(u.code, u.reason);
    return why ? `${u.machine} : ${why}` : u.machine;
  }).join(' · ');
}

export function formatNaEntries(entries: StatusEntry[] | null | undefined) {
  const reasons = [...new Set((entries || []).map((u) => noticeText(u.code, u.reason)).filter(Boolean))];
  return reasons.join(' · ');
}
