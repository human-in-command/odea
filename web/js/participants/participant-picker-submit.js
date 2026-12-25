
/** @template {keyof import('../../../tests/front/types/api.generated.js').Routes} R @typedef {import('../../../tests/front/types/api.generated.js').Reply<R>} Reply */
/** @typedef {import('./participant-picker-pure.js').Line} Line */
/** @typedef {import('./participant-picker-pure.js').Approval} Approval */
/** @typedef {import('./participant-picker-pure.js').LaunchBody} LaunchBody */
/** @typedef {import('./participant-picker.js').PickerContext} PickerContext */
/** @typedef {Error & { status?: number, body?: { error?: string, why?: string } | null }} ApiFailure */

/**
 * @typedef {Partial<Line> & { approval: Approval | null, exhausted: string | null, error: string }} RefusedLine
 */

/**
 * @typedef {object} SubmitApi
 * @property {() => void} materializeDraftIfNeed
 * @property {() => Promise<void>} create
 * @property {() => Promise<void>} append
 */

import { tp } from '../i18n/i18n-pure.js';
import { formatApiError } from '../core/core-pure.js';
import { api, clear, errorBox, h } from '../core/core.js';
import { approvalRequested, missingRefusal } from '../machines/machines-pure.js';
import { exhaustedRefusal, launchRequest } from './participant-picker-pure.js';
import { launchRefusalText } from './spawn-refusal-pure.js';

/** @param {PickerContext} ctx */
function materializeDraftIfNeed(ctx) {
  const { draft, roleIn, brief } = ctx;
  if (!ctx.embeddedDraft()) return;
  ctx.setLine({
    state: 'nouvelle',
    machine: draft.machine,
    tool: draft.tool,
    repo: draft.repo,
    folder: draft.folder,
    role: ctx.draftAutoRole(draft),
    brief: draft.brief,
    model: draft.model,
    modelKey: draft.modelKey,
    level: draft.level,
    effort: draft.effort,
    effortKey: draft.effortKey,
  });
  draft.role = '';
  draft.brief = '';
  draft.touched = false;
  roleIn.value = '';
  brief.value = '';
}

/**
 * @param {ApiFailure} err @param {LaunchBody} body
 * @param {boolean} approveHere the line offers to approve and launch again
 * @returns {string}
 */
function refusalText(err, body, approveHere) {
  return missingRefusal(err, body) || launchRefusalText(err, body, approveHere) || (err.body && err.body.why) || '';
}

/**
 * @param {PickerContext} ctx @param {string} subject @param {number | null} team
 */
function threadRequest(ctx, subject, team) {
  const goal = /** @type {HTMLInputElement} only a new thread has a goal */ (ctx.goal);
  // `materializeDraftIfNeed` has already put the draft in `lines`: only
  // `lines` is read, without doubling it.
  const v = launchRequest(team === null ? ctx.lines : [],
    { launchBody: ctx.launchBody, autoRole: ctx.draftAutoRole });
  const reqBody = {
    subject,
    type: 'closed',
    ...(goal.value.trim() ? { goal: goal.value.trim() } : {}),
    ...(team !== null ? { team_id: team } : {}),
    participants: v.participants,
  };
  return { reqBody, launches: v.launches };
}

/**
 * @param {number} threadId
 * @param {import('./participant-picker-pure.js').LaunchRequest['launches']} launches
 * @returns {Promise<RefusedLine[]>}
 */
async function launchInNewThread(threadId, launches) {
  /** @type {RefusedLine[]} */
  const refused = [];
  for (const l of launches) {
    try {
      await api('POST', `/api/v3/ui/threads/${threadId}/launch`, l.body);
    } catch (e) {
      const err = /** @type {ApiFailure} */ (e);
      const ex = exhaustedRefusal(err);
      const approval = approvalRequested(err);
      refused.push({
        ...l.resume, approval, exhausted: ex ? ex.why : null,
        // The refused lines reopen in a window that can launch: it shows the button.
        error: ex ? ex.why : refusalText(err, l.body, !!approval)
          || (err.status === 401 ? tp('cp.session_expired') : tp('cp.launch_refused')),
      });
    }
  }
  return refused;
}

/**
 * @param {PickerContext} ctx
 * @returns {{ team: number | null, subject: string } | null}
 */
function checkedCreation(ctx) {
  const { lines, status } = ctx;
  const subject = /** @type {HTMLInputElement} only a new thread is created */ (ctx.subject);
  const scope = /** @type {HTMLSelectElement} only a new thread is created */ (ctx.scope);
  const s = subject.value.trim();
  if (s.length < 3 || s.length > 200) {
    clear(status).appendChild(h('div', {
      class: 'error-line', role: 'alert',
      text: s ? tp('cp.subject_long') : tp('cp.subject_short'),
    }));
    subject.focus();
    return null;
  }
  const team = ctx.teamZone() ? Number(scope.value) : null;
  if (team === null) {
    const step = ctx.why();
    if (step) {
      status.textContent = step;
      for (const l of lines) if (l.state === 'nouvelle') l.open = true;
      ctx.paintAll();
      return null;
    }
    materializeDraftIfNeed(ctx);
  }
  return { team, subject: s };
}

/** @param {PickerContext} ctx */
async function create(ctx) {
  const { opts, status, go, msgInitial, initialMsgBlock } = ctx;
  const checked = checkedCreation(ctx);
  if (!checked) return;
  go.disabled = true;
  status.textContent = '';
  const { reqBody, launches } = threadRequest(ctx, checked.subject, checked.team);

  /** @type {Reply<'POST /api/v3/ui/threads'>} */
  let view;
  try {
    view = /** @type {Reply<'POST /api/v3/ui/threads'>} */ (await api('POST', '/api/v3/ui/threads', reqBody));
  } catch (e) {
    const err = /** @type {ApiFailure} */ (e);
    if (err.status !== 401) { clear(status).appendChild(errorBox(err)); go.disabled = false; }
    return;
  }

  const openingText = msgInitial && initialMsgBlock && !initialMsgBlock.hidden ? msgInitial.value.trim() : '';
  if (openingText && !launches.length) {
    try { await api('POST', '/api/v3/ui/message', { thread_id: view.id, content: openingText }); }
    catch (e) { /* the thread is created: we navigate to it even if the message fails */ }
  }

  const refused = await launchInNewThread(view.id, launches);
  ctx.close();
  if (opts.afterCreation) opts.afterCreation(view, refused);
}

/**
 * @param {PickerContext} ctx
 * @param {{ line: number, ref: string }[]} entries
 * @returns {Promise<number | null>}
 */
async function addParticipants(ctx, entries) {
  const { opts, histo } = ctx;
  let refusal = 0;
  for (const e of entries) {
    const reqBody = { participant: e.ref, history: histo.checked };
    try {
      await api('POST', `/api/v3/ui/threads/${opts.tid}/participants`, reqBody);
      ctx.withdraw(e.line);
    } catch (e2) {
      const err = /** @type {ApiFailure} */ (e2);
      if (err.status === 401) return null;
      refusal += 1;
      ctx.mark(e.line, formatApiError(err, tp('cp.add_refused')).why, null);
    }
  }
  return refusal;
}

/**
 * @param {PickerContext} ctx
 * @param {{ line: number, body: LaunchBody }[]} launches
 * @returns {Promise<{ refusal: number, toApprove: number } | null>}
 */
async function addLaunches(ctx, launches) {
  let refusal = 0;
  let toApprove = 0;
  for (const l of launches) {
    try {
      await api('POST', `/api/v3/ui/threads/${ctx.opts.tid}/launch`, l.body);
      ctx.withdraw(l.line);
    } catch (e) {
      const err = /** @type {ApiFailure} */ (e);
      if (err.status === 401) return null;
      const ex = exhaustedRefusal(err);
      if (ex) { ctx.markExhausted(l.line, ex.why); refusal += 1; continue; }
      const a = approvalRequested(err);
      if (a) toApprove += 1; else refusal += 1;
      ctx.mark(l.line, refusalText(err, l.body, !!(a && ctx.opts.launch)) || tp('cp.launch_refused'), a);
    }
  }
  return { refusal, toApprove };
}

/** @param {PickerContext} ctx */
async function append(ctx) {
  const { opts, status, go, lines } = ctx;
  const step = ctx.why();
  if (step) { status.textContent = step; return; }
  materializeDraftIfNeed(ctx);
  /** @type {{ line: number, ref: string }[]} */
  const entryList = [];
  /** @type {{ line: number, body: LaunchBody }[]} */
  const launches = [];
  for (const l of lines) {
    if (l.state === 'nouvelle') launches.push({ line: l.id, body: ctx.launchBody(l) });
    else {
      entryList.push({
        line: l.id, ref: /** @type {string} only a new session has none */ (l.ref),
      });
    }
  }
  go.disabled = true;
  status.textContent = '';
  const added = await addParticipants(ctx, entryList);
  if (added === null) return;
  const launched = await addLaunches(ctx, launches);
  if (launched === null) return;
  const refusal = added + launched.refusal;
  const { toApprove } = launched;
  if (launches.length && opts.afterLaunches) opts.afterLaunches();
  if (!refusal && !toApprove) { ctx.close(); return; }
  if (!refusal) {
    status.textContent = toApprove > 1
      ? tp('cp.many_wait', { n: toApprove })
      : tp('cp.one_waits');
  } else {
    status.textContent = refusal > 1
      ? tp('cp.many_refusals', { n: refusal })
      : tp('cp.one_refusal');
  }
  ctx.updateSentenceAndFooter();
}

/**
 * @param {PickerContext} ctx
 * @returns {SubmitApi}
 */
export function createSubmit(ctx) {
  return {
    materializeDraftIfNeed: () => materializeDraftIfNeed(ctx),
    create: () => create(ctx),
    append: () => append(ctx),
  };
}
