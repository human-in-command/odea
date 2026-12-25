/*
 * Odea v2 — thread-permission.js: the permission a thread session is waiting for, shown above
 * the composer while the blockage lasts (docs/conception-permissions.md § 8).
 *
 * The case: a session stayed 1 h 50 on a permission; the human wrote "I allow you" in the
 * thread (a session stopped on a permission does not read its thread), then clicked "Seen"
 * on the "For You" card. So the thread says it itself, and says it while the session waits.
 *
 * Data: `GET /api/v3/ui/threads/{id}/permissions` (the reader's sessions, those of the thread
 * only), reread at the thread heartbeat. Answer: the permission door, `POST
 * /api/v3/ui/permissions/{id}/answer`, same guards (once, fingerprint of the displayed input,
 * never "always"). Pure rules: permission-pure.js.
 */

import { sessionAddress, ago, api, clear, errorBox, h, doSessionName } from '../core/core.js';
import { inputFields, threadKey, threadCommand, threadInstruction, answerBody, isRequest, buttonsState,
  sendable, isOver, minutesLeft, errorText, doneText } from './permission-pure.js';
import { tp } from '../i18n/i18n-pure.js';

/** @typedef {import('./permission-pure.js').PermissionCard} PermissionCard */
/** @typedef {import('./permission-pure.js').InputField} InputField */
/**
 * @typedef {object} TwoSteps
 * @property {HTMLButtonElement} allow
 * @property {HTMLElement} label
 * @property {HTMLElement} hint
 * @property {HTMLButtonElement} deny
 * @property {HTMLButtonElement} send
 * @property {() => string|null} chosen
 * @property {(decision: string|null) => void} choose
 * @property {(inFlight: boolean) => void} onFlight
 * @property {() => void} onSent
 * @property {() => void} onOver
 */
/**
 * A card of the thread: the permission fields plus what names its session.
 * @typedef {PermissionCard & {id: number, since: string} & Parameters<typeof doSessionName>[0]} ThreadPermission
 */

/** @type {Set<number>} */
const expanded = new Set();   // ids of the requests whose input is unfolded
/** @type {Map<number, string>} */
const doneValue = new Map();    // id -> accepted decision ("transmitted" until it leaves)

/**
 * Reads what the thread must display; null if the read fails (the next tick will reread).
 * @param {number} tid
 * @param {Parameters<typeof api>[3]} [opts]
 * @returns {Promise<ThreadPermission[]|null>}
 */
export function readPermissionsThread(tid, opts) {
  return api('GET', `/api/v3/ui/threads/${tid}/permissions`, undefined, opts)
    .then((r) => (r && r.items) || [])
    .catch(() => null);
}

/**
 * Format a dense one-line shell command into readable lines on `; `, ` && `, ` || `
 * when it is long and has no line breaks yet.
 */
/** @param {string} text */
function formatShellCommand(text) {
  if (!text || text.includes('\n') || text.length < 140) return text;
  return text
    .replace(/\s*&&\s*/g, ' &&\n  ')
    .replace(/\s*\|\|\s*/g, ' ||\n  ')
    .replace(/;\s+/g, ';\n');
}

/**
 * Extract a short list of notable shell verbs/tools from a long command so the human
 * gets an at-a-glance summary without reading a wall of bash.
 */
/** @param {string} cmd */
function commandHighlights(cmd) {
  if (!cmd) return [];
  /** @type {Array<[RegExp, string]>} */
  const patterns = [
    [/\bdocker\s+compose\b/i, 'docker compose'],
    [/\bdocker\b/i, 'docker'],
    [/\brm\s+-[a-z]*f/i, 'rm -f'],
    [/\bkill\b/i, 'kill'],
    [/\bcurl\b[^;|&\n]*\|\s*(ba)?sh\b/i, 'curl | sh'],
    [/\bcurl\b/i, 'curl'],
    [/\bgit\s+push\b/i, 'git push'],
    [/\bsystemctl\b/i, 'systemctl'],
    [/\bnohup\b/i, 'nohup'],
    [/\bnode\b/i, 'node'],
    [/\bpython3?\b/i, 'python'],
    [/\bsudo\b/i, 'sudo'],
  ];
  /** @type {string[]} */
  const seen = [];
  for (const [re, label] of patterns) {
    if (re.test(cmd) && !seen.includes(label)) seen.push(label);
    if (seen.length >= 6) break;
  }
  return seen;
}

/**
 * The full input, unfoldable: long/multiline fields render as formatted code blocks,
 * short scalar parameters (like timeout) render as compact metadata chips.
 */
/**
 * @param {ThreadPermission} p
 * @param {string} shownDesc
 */
function expandableEntry(p, shownDesc) {
  const fields = inputFields(p.input, p.tool);
  /** @type {InputField[]} */
  const blocks = [];
  /** @type {InputField[]} */
  const chips = [];
  for (const c of fields) {
    if (shownDesc && c.name === 'description' && c.text === shownDesc) continue;
    const isScalar = c.name && c.name !== 'command' && c.name !== 'content'
      && !c.text.includes('\n') && c.text.length <= 60;
    if (isScalar) chips.push(c);
    else blocks.push(c);
  }
  const showFieldLabel = blocks.length > 1;
  return h('details', { class: 'pt-permission-entry' },
    h('summary', { text: tp('perm.full_input') }),
    h('div', { class: 'pt-permission-fields' },
      ...blocks.map((c) => h('div', { class: 'pt-permission-champ' },
        showFieldLabel && c.name ? h('div', { class: 'pt-permission-field-name', text: c.name }) : null,
        h('pre', { class: 'pt-permission-cmd', text: c.name === 'command' ? formatShellCommand(c.text) : c.text }))),
      chips.length ? h('div', { class: 'pt-permission-meta-row' },
        ...chips.map((c) => h('span', { class: 'pt-permission-meta-chip', text: `${c.name}: ${c.text}` }))) : null));
}

/**
 * The actions of a request, shared by "For You" (for-you.js) and the thread banner: the
 * unfoldable input, Allow (or "Read the whole command" while a cut command is not unfolded)
 * / Deny and its reason, the readable notice in place of Allow when the input is cut, the
 * state line. `expanded` and `doneValue`: the state kept from one refresh to the next,
 * specific to each view.
 * @param {PermissionCard & {id: number}} p
 * @param {Set<number>} expanded
 * @param {Map<number, string>} doneValue
 * @param {{shownDesc?: string, onToggle?: ((open: boolean) => void)|null, steps?: TwoSteps|null}} [options]
 */
export function requestActions(p, expanded, doneValue, { shownDesc = '', onToggle = null, steps = null } = {}) {
  const stat = h('div', { class: 'pt-qstat' });
  const notice = h('p', { class: 'pt-permission-notice' });
  const reason = h('input', { class: 'pt-permission-reason', type: 'text', maxlength: '500',
    placeholder: tp('perm.deny_reason_ph'), 'aria-label': tp('perm.deny_reason_aria') });
  const bAut = steps ? steps.allow : h('button', { class: 'btn primary', type: 'button', text: tp('perm.allow') });
  const bRef = steps ? steps.deny : h('button', { class: 'btn danger', type: 'button', text: tp('perm.deny') });
  const details = expandableEntry(/** @type {ThreadPermission} */ (p), shownDesc);
  let inFlight = false;
  let ended = false;
  let action = 'allow';
  const paint = () => {
    const done = doneValue.get(p.id);
    const e = buttonsState(p, { expanded: expanded.has(p.id), inFlight: inFlight || !!done });
    action = e.allow.action;
    bAut.hidden = !e.allow.visible;
    bAut.disabled = !e.allow.enabled;
    (steps ? steps.label : bAut).textContent = e.allow.label;
    bRef.hidden = !e.deny.visible;
    bRef.disabled = !e.deny.enabled;
    reason.hidden = !e.deny.visible;
    reason.disabled = !e.deny.enabled;
    notice.textContent = done ? doneText(done) : e.notice;
    notice.hidden = !notice.textContent;
    if (!steps) return;
    steps.hint.hidden = action === 'deplier';
    const chosen = steps.chosen();
    for (const [button, decision] of /** @type {const} */ ([[bAut, 'allow'], [bRef, 'deny']])) {
      const on = chosen === decision && sendable(e, decision);
      button.classList.toggle('chosen', on);
      button.setAttribute('aria-pressed', String(on));
    }
    steps.send.disabled = inFlight || !!done || !sendable(e, chosen);
    if (ended) for (const el of [bAut, bRef, reason, steps.send]) el.disabled = true;
  };
  const send = async (/** @type {string} */ decision) => {
    inFlight = true;
    steps?.onFlight(true);
    paint();
    clear(stat);
    try {
      await api('POST', `/api/v3/ui/permissions/${p.id}/answer`, answerBody(p, decision, reason.value));
      doneValue.set(p.id, decision);
      steps?.onSent();
    } catch (e) {
      if (e.status !== 401) {
        const t = errorText(e.body && e.body.error);
        stat.appendChild(t ? h('div', { class: 'error-line', role: 'alert', text: t }) : errorBox(e));
        if (isOver(e.body && e.body.error)) steps?.onOver();
      }
    }
    inFlight = false;
    steps?.onFlight(false);
    paint();
  };
  const press = (/** @type {string} */ decision) => {
    if (!steps) {
      send(decision);
      return;
    }
    steps.choose(steps.chosen() === decision ? null : decision);
    paint();
  };
  steps?.send.addEventListener('click', () => {
    const decision = steps.chosen();
    if (decision && sendable(buttonsState(p, { expanded: expanded.has(p.id), inFlight }), decision)) send(decision);
  });
  bAut.addEventListener('click', () => {
    if (action === 'deplier') {
      details.open = true; // the "toggle" repaints: Allow takes the place
      details.scrollIntoView({ block: 'nearest' });
      return;
    }
    press('allow');
  });
  bRef.addEventListener('click', () => press('deny'));
  details.open = expanded.has(p.id);
  details.addEventListener('toggle', () => {
    if (details.open) expanded.add(p.id); else expanded.delete(p.id);
    if (onToggle) onToggle(details.open);
    paint();
  });
  paint();
  const end = () => { ended = true; paint(); };
  return { end, details, actions: steps ? null : h('div', { class: 'pt-compact-actions' }, bAut, bRef, reason), reason, notice, stat };
}

/** @param {ThreadPermission} p */
function card(p) {
  const request = isRequest(p);
  const cmd = threadCommand(p);
  const desc = request && p.description && p.description !== cmd ? p.description : '';
  const instruction = threadInstruction(p);
  const remainder = request ? minutesLeft(p, Date.now()) : null;
  const ageText = tp('perm.waiting_since', { ago: ago(p.since) })
    + (remainder === null ? '' : tp('perm.timeout_terminal', { min: remainder }));
  const el = h('div', { class: 'card pt-compact pt-permission thread-permission',
    dataset: { aid: String(p.id), cle: threadKey(p) }, role: 'status' });
  const hasActions = request && (p.options || []).length > 0;
  const g = hasActions
    ? requestActions(p, expanded, doneValue, {
      shownDesc: desc,
      onToggle: (/** @type {boolean} */ open) => el.classList.toggle('is-expanded', open),
    })
    : null;
  if (g && g.details.open) el.classList.add('is-expanded');
  const isLongCmd = !!(cmd && (cmd.length > 140 || cmd.includes('\n')));
  const highlights = isLongCmd && desc ? commandHighlights(cmd) : [];
  el.append(...[
    h('div', { class: 'pt-permission-head' },
      h('span', { class: 'pt-permission-who' },
        h('span', { class: 'pt-compact-name', text: doSessionName(p), title: sessionAddress(p) }),
        p.tool ? h('span', { class: 'pt-permission-tool', text: p.tool }) : null),
      h('span', { class: 'pt-permission-age', text: ageText })),
    desc ? h('p', { class: 'pt-permission-desc', text: desc }) : null,
    highlights.length ? h('div', { class: 'pt-permission-meta-row' },
      ...highlights.map((tag) => h('span', { class: 'pt-permission-meta-chip', text: tag }))) : null,
    cmd && !(isLongCmd && desc) ? h('pre', { class: 'pt-permission-cmd pt-permission-preview', text: cmd }) : null,
    ...(g ? [g.details, g.actions, g.notice, g.stat] : []),
    instruction ? h('p', { class: 'pt-compact-line faint', text: instruction }) : null,
  ].filter(Boolean));
  return el;
}

/** The zone, empty and hidden while no thread session is waiting. */
export function threadPermissionsZone() {
  return h('div', { class: 'thread-permissions', hidden: true, 'aria-live': 'polite' });
}

/**
 * Places the list read: an input whose key has not changed stays in place (typed reason,
 * unfolded input, "transmitted" survive the heartbeat); others redraw, parties leave. `null`
 * (failed read): nothing moves.
 * @param {HTMLElement|null|undefined} zone
 * @param {ThreadPermission[]|null} items
 */
export function setPermissionsThread(zone, items) {
  if (!zone || !items) return;
  const before = new Map(Array.from(zone.children, (el) => [/** @type {HTMLElement} */ (el).dataset.cle, el]));
  const keep = new Set(items.map(threadKey));
  for (const [key, el] of before) if (!keep.has(key || '')) el.remove();
  let previousEntry = null;
  for (const p of items) {
    const key = threadKey(p);
    const el = before.get(key) || card(p);
    if (previousEntry ? previousEntry.nextSibling !== el : zone.firstChild !== el) {
      zone.insertBefore(el, previousEntry ? previousEntry.nextSibling : zone.firstChild);
    }
    previousEntry = el;
  }
  const ids = new Set(items.map((p) => p.id));
  for (const id of [...doneValue.keys()]) if (!ids.has(id)) doneValue.delete(id);
  zone.hidden = items.length === 0;
}
