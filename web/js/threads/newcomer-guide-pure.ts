import { tp } from '../i18n/i18n-pure.js';
import { launchRefusalText } from '../participants/spawn-refusal-pure.ts';

export type GuideStep = {id: string, state: string};
export type GuideAgent = {machine_id: number, machine: string, tool: string, name: string, version?: string, state: string};
export type GuideTool = {tool: string, name: string, install: Record<string, string>, doc_url: string};
export type Guide = {steps: GuideStep[], machine: string, agents: GuideAgent[], recommended: GuideTool|null, others: GuideTool[],
  ask: {machine: string, tool: string, name: string}|null};

/** The three steps, in order, with their i18n keys. */
const STEP_TITLES: Record<string, string> = {
  connect: 'guide.step_connect',
  agent: 'guide.step_agent',
  ask: 'guide.step_ask',
};

export function stepViews(guide: Guide): {id: string, n: number, state: string, titleKey: string, done: {key: string, params: object}|null}[] {
  const agents = guide.agents || [];
  const ready = agents.find((a) => a.state === 'ready') || null;
  return (guide.steps || []).map((s, i) => {
    let done: {key: string, params: object}|null = null;
    if (s.state === 'done' && s.id === 'connect' && guide.machine) done = { key: 'guide.done_machine', params: { machine: guide.machine } };
    if (s.state === 'done' && s.id === 'agent' && ready) done = { key: 'guide.done_agent', params: { agent: ready.name } };
    return { id: s.id, n: i + 1, state: s.state, titleKey: STEP_TITLES[s.id] || '', done };
  });
}

export function installLine(tool: GuideTool|null, system: string|null): string {
  const lines = (tool && tool.install) || {};
  if (system && lines[system]) return lines[system];
  for (const k of ['linux', 'macos', 'windows']) if (lines[k]) return lines[k];
  return '';
}

export function toolLink(tool: GuideTool): {href: string, external: boolean} {
  return tool.doc_url ? { href: tool.doc_url, external: true } : { href: '/machines', external: false };
}

export function approvalBody(a: GuideAgent) {
  return { machine_id: a.machine_id, kind: 'tool', key: a.tool, state: 'confirmed' };
}

const MIN_QUESTION = 3;
const MAX_SUBJECT = 80;

export function subjectOf(text: string) {
  const line = String(text || '').trim().split(/\r?\n/)[0].trim();
  if (line.length <= MAX_SUBJECT) return line;
  const cut = line.slice(0, MAX_SUBJECT);
  const at = cut.lastIndexOf(' ');
  return (at > MAX_SUBJECT / 2 ? cut.slice(0, at) : cut).trim();
}

export function askBody(guide: Guide, text: string) {
  const question = String(text || '').trim();
  if (!guide || !guide.ask || question.length < MIN_QUESTION) return null;
  return {
    machine: guide.ask.machine,
    tool: guide.ask.tool,
    brief: question,
    // No project yet: connector prepares the starter folder for this first thread.
    starter: true,
    new_thread: { subject: subjectOf(question) },
  };
}

/** The thread a launch answer opened, or null. */
export function launchedThread(res: any) {
  const id = res && ((res.action && res.action.thread_id) || res.thread_id);
  return Number(id) > 0 ? Number(id) : null;
}

export function launchFailureText(err: any, body: {machine?: string}|null|undefined, agent: string) {
  const known = launchRefusalText(err, body);
  if (known) return known;
  const b = (err && err.body) || {};
  if (b.error === 'starter_unavailable') {
    const details = (b.details || {} as import('../../../tests/front/types/api.generated.js').Apiv3LaunchRefusalDetails);
    const machine = details.machine || (body && body.machine) || '';
    return tp('guide.fail_starter', { agent, machine });
  }
  const field = Array.isArray(b.fields) ? b.fields.map((f: {name?: string}|null) => f && f.name) : [];
  if (b.error === 'invalid_field' && field.includes('model')) return tp('guide.fail_model', { agent });
  return tp('guide.fail_other', { agent });
}

export function welcomeName(user: {display_name?: string|null, login?: string|null}|null) {
  return (user && (user.display_name || user.login)) || '';
}
