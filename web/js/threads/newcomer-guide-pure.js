// @ts-check

import { tp } from '../i18n/i18n-pure.js';
import { launchRefusalText } from '../participants/spawn-refusal-pure.js';

/**
 * @typedef {{id: string, state: string}} GuideStep
 * @typedef {{machine_id: number, machine: string, tool: string, name: string, version?: string, state: string}} GuideAgent
 * @typedef {{tool: string, name: string, install: Object<string,string>, doc_url: string}} GuideTool
 * @typedef {{steps: GuideStep[], machine: string, agents: GuideAgent[], recommended: GuideTool|null, others: GuideTool[],
 *   ask: {machine: string, tool: string, name: string}|null}} Guide
 */

/** The three steps, in order, with their i18n keys. @type {Object<string,string>} */
const STEP_TITLES = {
  connect: 'guide.step_connect',
  agent: 'guide.step_agent',
  ask: 'guide.step_ask',
};

/**
 * @param {Guide} guide
 * @returns {{id: string, n: number, state: string, titleKey: string, done: {key: string, params: object}|null}[]}
 */
export function stepViews(guide) {
  const agents = guide.agents || [];
  const ready = agents.find((a) => a.state === 'ready') || null;
  return (guide.steps || []).map((s, i) => {
    /** @type {{key: string, params: object}|null} */
    let done = null;
    if (s.state === 'done' && s.id === 'connect' && guide.machine) done = { key: 'guide.done_machine', params: { machine: guide.machine } };
    if (s.state === 'done' && s.id === 'agent' && ready) done = { key: 'guide.done_agent', params: { agent: ready.name } };
    return { id: s.id, n: i + 1, state: s.state, titleKey: STEP_TITLES[s.id] || '', done };
  });
}

/**
 * @param {GuideTool|null} tool @param {string|null} system
 * @returns {string}
 */
export function installLine(tool, system) {
  const lines = (tool && tool.install) || {};
  if (system && lines[system]) return lines[system];
  for (const k of ['linux', 'macos', 'windows']) if (lines[k]) return lines[k];
  return '';
}

/**
 * @param {GuideTool} tool
 * @returns {{href: string, external: boolean}}
 */
export function toolLink(tool) {
  return tool.doc_url ? { href: tool.doc_url, external: true } : { href: '/machines', external: false };
}

/** @param {GuideAgent} a */
export function approvalBody(a) {
  return { machine_id: a.machine_id, kind: 'tool', key: a.tool, state: 'confirmed' };
}

const MIN_QUESTION = 3;
const MAX_SUBJECT = 80;

/**
 * @param {string} text
 */
export function subjectOf(text) {
  const line = String(text || '').trim().split(/\r?\n/)[0].trim();
  if (line.length <= MAX_SUBJECT) return line;
  const cut = line.slice(0, MAX_SUBJECT);
  const at = cut.lastIndexOf(' ');
  return (at > MAX_SUBJECT / 2 ? cut.slice(0, at) : cut).trim();
}

/**
 * @param {Guide} guide @param {string} text
 */
export function askBody(guide, text) {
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

/** The thread a launch answer opened, or null. @param {any} res */
export function launchedThread(res) {
  const id = res && ((res.action && res.action.thread_id) || res.thread_id);
  return Number(id) > 0 ? Number(id) : null;
}

/**
 * @param {any} err @param {{machine?: string}|null|undefined} body @param {string} agent
 */
export function launchFailureText(err, body, agent) {
  const known = launchRefusalText(err, body);
  if (known) return known;
  const b = (err && err.body) || {};
  if (b.error === 'starter_unavailable') {
    const details = /** @type {import('../../../tests/front/types/api.generated.js').Apiv3LaunchRefusalDetails} */ (b.details || {});
    const machine = details.machine || (body && body.machine) || '';
    return tp('guide.fail_starter', { agent, machine });
  }
  const field = Array.isArray(b.fields) ? b.fields.map((/** @type {{name?: string}|null} */ f) => f && f.name) : [];
  if (b.error === 'invalid_field' && field.includes('model')) return tp('guide.fail_model', { agent });
  return tp('guide.fail_other', { agent });
}

/**
 * @param {{display_name?: string|null, login?: string|null}|null} user
 */
export function welcomeName(user) {
  return (user && (user.display_name || user.login)) || '';
}
