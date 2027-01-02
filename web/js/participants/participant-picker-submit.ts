
import type { Apiv3InviteAddedResponse, Reply } from '../../../tests/front/types/api.generated.js';
export type Line = import('./participant-picker-pure.ts').Line;
export type Approval = import('./participant-picker-pure.ts').Approval;
export type LaunchBody = import('./participant-picker-pure.ts').LaunchBody;
export type PickerContext = import('./participant-picker.ts').PickerContext;
export type LaunchTally = import('./participant-picker-pure.ts').LaunchTally;
export type ApiFailure = Error & { status?: number, body?: { error?: string, why?: string } | null };

export type RefusedLine = Partial<Line> & { approval: Approval | null, pending: PendingConfirmation | null, error: string };

export type SubmitApi = {
  materializeDraftIfNeed: () => void;
  create: () => Promise<void>;
  append: () => Promise<void>;
};

import { tp } from '../i18n/i18n-pure.ts';
import { formatApiError } from '../core/core-pure.ts';
import { api, clear, errorBox, h } from '../core/core.ts';
import { approvalRequested } from '../machines/machines-pure.ts';
import { appendOutcome, confirmableRefusal, inviteWarningText, launchRequest } from './participant-picker-pure.ts';
import type { PendingConfirmation } from './participant-picker-pure.ts';
import { launchRefusalText } from './spawn-refusal-pure.ts';

function materializeDraftIfNeed(ctx: PickerContext) {
  const { draft, roleIn, brief } = ctx;
  if (!ctx.embeddedDraft()) return;
  if (ctx.opts.seat) ctx.lines.splice(0);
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
  if (ctx.opts.seat) return;
  draft.role = '';
  draft.brief = '';
  draft.touched = false;
  roleIn.value = '';
  brief.value = '';
}

function refusalText(err: ApiFailure, body: LaunchBody, approveHere: boolean): string {
  return launchRefusalText(err, body, approveHere) || (err.body && err.body.why) || '';
}

function threadRequest(ctx: PickerContext, subject: string, team: number | null) {
  const goal = (ctx.goal as HTMLInputElement);
  // `materializeDraftIfNeed` has already put the draft in `lines`: only
  // `lines` is read, without doubling it.
  const v = launchRequest(team === null ? ctx.lines : [],
    { launchBody: ctx.launchBody, autoRole: ctx.draftAutoRole });
  const reqBody = {
    subject,
    ...(goal.value.trim() ? { goal: goal.value.trim() } : {}),
    ...(team !== null ? { team_id: team } : {}),
    participants: v.participants,
  };
  return { reqBody, launches: v.launches };
}

async function launchInNewThread(threadId: number, launches: import('./participant-picker-pure.ts').LaunchRequest['launches']): Promise<RefusedLine[]> {
  const refused: RefusedLine[] = [];
  for (const l of launches) {
    try {
      await api('POST', `/api/v3/ui/threads/${threadId}/launch`, l.body);
    } catch (e) {
      const err = (e as ApiFailure);
      const ask = confirmableRefusal(err);
      const approval = approvalRequested(err);
      refused.push({
        ...l.resume, approval, pending: ask,
        error: ask ? '' : refusalText(err, l.body, !!approval)
          || (err.status === 401 ? tp('cp.session_expired') : tp('cp.launch_refused')),
      });
    }
  }
  return refused;
}

function checkedCreation(ctx: PickerContext): { team: number | null, subject: string } | null {
  const { lines, status } = ctx;
  const subject = (ctx.subject as HTMLInputElement);
  const scope = (ctx.scope as HTMLSelectElement);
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

async function fillSeat(ctx: PickerContext) {
  const { opts, status, go, lines } = ctx;
  const line = lines.find((held) => held.state === 'nouvelle');
  if (!line || !opts.launch) return;
  go.disabled = true;
  status.textContent = '';
  const body = ctx.launchBody(line);
  try {
    await opts.launch(body);
  } catch (e) {
    const err = (e as ApiFailure);
    if (err.status === 401) return;
    const ask = confirmableRefusal(err);
    const approval = approvalRequested(err);
    if (ask) ctx.askConfirmation(line.id, ask);
    else ctx.mark(line.id, refusalText(err, body, !!approval) || tp('cp.launch_refused'), approval);
    ctx.paintAll();
    return;
  }
  ctx.close();
  if (opts.onLaunched) opts.onLaunched();
}

async function create(ctx: PickerContext) {
  const { opts, status, go, msgInitial, initialMsgBlock } = ctx;
  const checked = checkedCreation(ctx);
  if (!checked) return;
  if (opts.seat) return fillSeat(ctx);
  go.disabled = true;
  status.textContent = '';
  const { reqBody, launches } = threadRequest(ctx, checked.subject, checked.team);

  let view: Reply<'POST /api/v3/ui/threads'>;
  try {
    view = ((await api('POST', '/api/v3/ui/threads', reqBody)) as Reply<'POST /api/v3/ui/threads'>);
  } catch (e) {
    const err = (e as ApiFailure);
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

type Invited = Partial<Apiv3InviteAddedResponse> & { pending_invitation?: boolean };

async function addParticipants(ctx: PickerContext, entries: { line: number, ref: string }[]): Promise<{ refusal: number, warnings: string[] } | null> {
  const { opts, histo } = ctx;
  let refusal = 0;
  const warnings: string[] = [];
  for (const e of entries) {
    const reqBody = { agent: e.ref, history: histo.checked };
    try {
      const answer = (await api('POST', `/api/v3/ui/threads/${opts.tid}/participants`, reqBody)) as Invited | null;
      const note = inviteWarningText(answer);
      if (note) warnings.push(note);
      ctx.withdraw(e.line);
    } catch (e2) {
      const err = (e2 as ApiFailure);
      if (err.status === 401) return null;
      refusal += 1;
      ctx.mark(e.line, formatApiError(err, tp('cp.add_refused')).why, null);
    }
  }
  return { refusal, warnings };
}

async function addLaunches(ctx: PickerContext, launches: { line: number, body: LaunchBody }[]): Promise<(LaunchTally & { refusal: number }) | null> {
  let refusal = 0;
  let toApprove = 0;
  let chain = 0;
  for (const l of launches) {
    try {
      await api('POST', `/api/v3/ui/threads/${ctx.opts.tid}/launch`, l.body);
      ctx.withdraw(l.line);
    } catch (e) {
      const err = (e as ApiFailure);
      if (err.status === 401) return null;
      const ask = confirmableRefusal(err);
      if (ask) {
        ctx.askConfirmation(l.line, ask);
        if (ask.kind === 'running') chain += 1; else refusal += 1;
        continue;
      }
      const a = approvalRequested(err);
      if (a) toApprove += 1; else refusal += 1;
      ctx.mark(l.line, refusalText(err, l.body, !!(a && ctx.opts.launch)) || tp('cp.launch_refused'), a);
    }
  }
  return { refusal, toApprove, chain };
}

async function append(ctx: PickerContext) {
  const { opts, status, go, lines } = ctx;
  const step = ctx.why();
  if (step) { status.textContent = step; return; }
  materializeDraftIfNeed(ctx);
  const entryList: { line: number, ref: string }[] = [];
  const launches: { line: number, body: LaunchBody }[] = [];
  for (const l of lines) {
    if (l.state === 'nouvelle') launches.push({ line: l.id, body: ctx.launchBody(l) });
    else {
      entryList.push({
        line: l.id, ref: (l.ref as string),
      });
    }
  }
  go.disabled = true;
  status.textContent = '';
  const added = await addParticipants(ctx, entryList);
  if (added === null) return;
  const launched = await addLaunches(ctx, launches);
  if (launched === null) return;
  const refusal = added.refusal + launched.refusal;
  if (launches.length && opts.afterLaunches) opts.afterLaunches();
  const outcome = appendOutcome({ refusal, toApprove: launched.toApprove, chain: launched.chain });
  if (outcome.close && !added.warnings.length) { ctx.close(); return; }
  status.textContent = [...added.warnings, outcome.close ? '' : outcome.text].filter(Boolean).join(' ');
  ctx.updateSentenceAndFooter();
}

export function createSubmit(ctx: PickerContext): SubmitApi {
  return {
    materializeDraftIfNeed: () => materializeDraftIfNeed(ctx),
    create: () => create(ctx),
    append: () => append(ctx),
  };
}
