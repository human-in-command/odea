/*
 * Odea v2 — participant-picker-chips.js: the "Selected" chips of the participant picker
 * modal (see participant-picker.js), their detailed lines, and the two 409 requests a
 * refused launch opens (repository approval, exhausted subscription).
 *
 * Native ES module, no build tool; wired by participant-picker-catalog.js.
 */

/** @typedef {import('./participant-picker-pure.js').Line} Line */
/** @typedef {import('./participant-picker-pure.js').LaunchBody} LaunchBody */
/** @typedef {import('./participant-picker.js').PickerContext} PickerContext */
/** @typedef {Error & { status?: number, body?: { error?: string, why?: string } | null }} ApiFailure */

import { tp } from '../i18n/i18n-pure.js';
import { api, clear, h, doSessionName, toolName } from '../core/core.js';
import {
  agentName, approvalBody, approvalRequested, launchSentence, missingRefusal,
} from '../machines/machines-pure.js';
import { exhaustedRefusal } from './participant-picker-pure.js';
import { avatar, isHumanType } from './participant-picker-cards.js';
import { launchRefusalText } from './spawn-refusal-pure.js';

/** @param {PickerContext} ctx @param {Line} l */
function chip(ctx, l) {
  /** @type {import('./participant-picker-pure.js').CandidateRow} */
  const c = l.c || { agent_type: null };
  const name = l.title ? l.title : l.state === 'existante' ? (doSessionName(c) || l.ref || '')
    : l.state === 'poste' ? (agentName(c) || l.ref || '') : (l.role.trim() || ctx.draftAutoRole(l));
  const chipTitle = {
    existante: tp('cp.chip_in'),
    poste: tp('cp.chip_idle'),
    nouvelle: tp('cp.chip_new'),
  }[l.state];
  const attrs = {
    class: 'fp-chip-b', title: [l.ref, chipTitle, l.error].filter(Boolean).join('\n'),
    ...(l.state !== 'existante' ? { type: 'button', onclick: () => { l.open = !l.open; ctx.paintAll(); } } : {}),
  };
  return h('span', { class: 'fp-chip' + (l.state === 'existante' ? '' : ' neuf') },
    h(l.state === 'existante' ? 'span' : 'button', attrs,
      avatar(l.state === 'nouvelle' ? { init: '+' }
        : { title: name, human: isHumanType(c.agent_type), session_id: null }, false),
      h('span', { class: 'fp-chip-n', text: name }),
      l.state === 'existante' ? null : h('span', { class: 'fp-chip-m', text: tp('cp.to_launch') })),
    h('button', {
      class: 'ppl-x fp-x', type: 'button', text: '×',
      title: tp('cp.remove'), 'aria-label': tp('cp.remove_name', { nom: name }), onclick: () => ctx.withdraw(l.id),
    }));
}

/**
 * After the launch of a line sent from its own request: the line leaves, and the window
 * closes with the last one.
 * @param {PickerContext} ctx @param {Line} l
 */
function launched(ctx, l) {
  ctx.withdraw(l.id);
  if (ctx.opts.onLaunched) ctx.opts.onLaunched();
  if (!ctx.lines.length) ctx.close();
}

/** The buttons and the status of a request. */
function requestParts(/** @type {string} */ yesLabel) {
  const yes = /** @type {HTMLButtonElement} */ (h('button', { class: 'btn primary small', type: 'button', text: yesLabel }));
  const no = /** @type {HTMLButtonElement} */ (h('button', { class: 'btn small', type: 'button', text: tp('cp.cancel') }));
  const state = /** @type {HTMLElement} */ (h('span', { class: 'ppl-err', role: 'status' }));
  return { yes, no, state };
}

/**
 * The approval given: records it, then launches again.
 * @param {PickerContext} ctx @param {Line} l @param {ReturnType<typeof requestParts>} parts
 */
async function approveAndLaunch(ctx, l, { yes, no, state }) {
  const { opts } = ctx;
  const a = l.approval;
  if (!a || !opts.launch) return;
  yes.disabled = no.disabled = true;
  state.textContent = tp('cp.approving');
  try {
    await api('POST', '/api/v3/ui/machines/choices', approvalBody(a));
  } catch (e) {
    const err = /** @type {ApiFailure} */ (e);
    if (err.status === 401) return;
    yes.disabled = no.disabled = false;
    state.textContent = (err.body && err.body.why) || tp('cp.approval_refused');
    return;
  }
  state.textContent = tp('cp.launching');
  const reqBody = ctx.launchBody(l);
  try {
    await opts.launch(reqBody);
  } catch (e) {
    const err = /** @type {ApiFailure} */ (e);
    if (err.status === 401) return;
    const ex = exhaustedRefusal(err);
    if (ex) { ctx.markExhausted(l.id, ex.why); return; }
    l.approval = approvalRequested(err);
    l.error = missingRefusal(err, reqBody) || launchRefusalText(err, reqBody, !!l.approval) || (err.body && err.body.why) || tp('cp.launch_refused');
    ctx.paintAll();
    return;
  }
  launched(ctx, l);
}

/** @param {PickerContext} ctx @param {Line} l */
function approvalRequest(ctx, l) {
  const filePath = /** @type {HTMLElement} */ (h('div', { class: 'mono cp-dem-path' }));
  const parts = requestParts(tp('cp.approve_launch'));
  const { yes, no, state } = parts;
  const who = /** @type {HTMLElement} */ (h('div', { class: 'faint cp-dem-help' }));
  const el = /** @type {HTMLElement} */ (h('div', { class: 'cp-request', role: 'group', 'aria-label': tp('cp.approve_ask') },
    h('div', { class: 'cp-dem-q', text: tp('cp.approve_ask') }), filePath, who,
    h('div', { class: 'ppl-add-act' }, no, yes), state));
  const update = () => {
    const a = l.approval;
    el.hidden = !a;
    if (!a) return;
    filePath.textContent = a.path;
    who.textContent = tp('cp.not_approved', { machine: a.machine, outil: toolName(a.tool || l.tool) });
    yes.disabled = no.disabled = false;
    yes.hidden = !ctx.opts.launch;
    state.textContent = '';
  };
  no.addEventListener('click', () => {
    l.approval = null;
    l.error = tp('cp.cancelled_untrusted');
    ctx.paintAll();
  });
  yes.addEventListener('click', () => approveAndLaunch(ctx, l, parts));
  update();
  return el;
}

/**
 * Resends the launch of an exhausted subscription with confirm_exhausted.
 * @param {PickerContext} ctx @param {Line} l @param {ReturnType<typeof requestParts>} parts
 */
async function launchExhausted(ctx, l, { yes, no, state }) {
  const { opts } = ctx;
  if (!l.exhausted || !opts.launch) return;
  yes.disabled = no.disabled = true;
  state.textContent = tp('cp.launching');
  const reqBody = { ...ctx.launchBody(l), confirm_exhausted: true };
  try {
    await opts.launch(reqBody);
  } catch (e) {
    const err = /** @type {ApiFailure} */ (e);
    if (err.status === 401) return;
    const ex = exhaustedRefusal(err);
    if (ex) ctx.markExhausted(l.id, ex.why);
    else {
      l.exhausted = null;
      l.error = missingRefusal(err, reqBody) || launchRefusalText(err, reqBody) || (err.body && err.body.why) || tp('cp.launch_refused');
      ctx.paintAll();
    }
    return;
  }
  launched(ctx, l);
}

// A launch refused with 409 account_exhausted: the server's `why`, and a
// "Launch anyway" button that resends the same body with confirm_exhausted.
/** @param {PickerContext} ctx @param {Line} l */
function exhaustedRequest(ctx, l) {
  const parts = requestParts(tp('cp.exhausted_launch'));
  const { yes, no, state } = parts;
  const el = /** @type {HTMLElement} */ (h('div', { class: 'cp-request', role: 'group', 'aria-label': tp('cp.exhausted_ask') },
    h('div', { class: 'cp-dem-q', text: tp('cp.exhausted_ask') }),
    h('div', { class: 'faint cp-dem-help', text: l.exhausted || '' }),
    h('div', { class: 'ppl-add-act' }, no, yes), state));
  const update = () => {
    el.hidden = !l.exhausted;
    yes.hidden = !ctx.opts.launch;
    yes.disabled = no.disabled = false;
    state.textContent = '';
  };
  no.addEventListener('click', () => {
    l.exhausted = null;
    l.error = tp('cp.cancelled_exhausted');
    ctx.paintAll();
  });
  yes.addEventListener('click', () => launchExhausted(ctx, l, parts));
  update();
  return el;
}

/** The line of an agent launched at its post: its role in the thread and its model. */
function postLine(/** @type {PickerContext} */ ctx, /** @type {Line} */ l) {
  const roleName = /** @type {HTMLInputElement} */ (h('input', {
    type: 'text', class: 'ppl-add-sel cp-role', maxlength: 60,
    value: l.role || '', placeholder: tp('cp.launched_role_ph'),
    'aria-label': tp('cp.launched_role_aria', { ref: l.ref || '' }),
  }));
  roleName.addEventListener('input', () => { l.role = roleName.value; ctx.updateSentenceAndFooter(); });
  const box = /** @type {HTMLElement} */ (h('div', { class: 'fp-line poste' },
    h('div', { class: 'fp-line-t', text: agentName(l.c || { agent_type: null }) || l.ref }), roleName));
  if (ctx.opts.modelPerLine) {
    const selM = ctx.modelPicker(l, tp('cp.launched_model_aria', { ref: l.ref || '' }));
    l.updateOffer = () => { selM.maj(); };
    box.appendChild(selM.el);
    selM.maj();
  }
  if (l.error) box.appendChild(h('div', { class: 'ppl-err cp-error', role: 'alert', text: l.error }));
  return box;
}

/** The sentence of a new session, its error and its requests. */
function newSessionLine(/** @type {PickerContext} */ ctx, /** @type {Line} */ l) {
  const error = h('div', { class: 'ppl-err cp-error', role: 'alert', hidden: !l.error, text: l.error || '' });
  return h('div', { class: 'fp-line nouvelle' },
    h('div', { class: 'fp-sentence' },
      h('span', {
        text: launchSentence({
          tool: ctx.toolLib(l.tool), machine: l.machine,
          repo: l.repo, folder: l.folder && l.folder.path, role: l.role, inThread: ctx.inThread,
        }) || '',
      })),
    error,
    approvalRequest(ctx, l),
    exhaustedRequest(ctx, l));
}

/** @param {PickerContext} ctx */
export function paintChipsAndDetailed(ctx) {
  const { lines, inside, chips, detailed } = ctx;
  inside.hidden = !lines.length;
  clear(chips);
  lines.forEach((l) => chips.appendChild(chip(ctx, l)));
  clear(detailed);
  for (const l of lines) {
    if (l.state === 'poste') detailed.appendChild(postLine(ctx, l));
    else if (l.state === 'nouvelle' && l.open) detailed.appendChild(newSessionLine(ctx, l));
  }
}
