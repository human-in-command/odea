
export type Line = import('./participant-picker-pure.ts').Line;
export type LaunchBody = import('./participant-picker-pure.ts').LaunchBody;
export type PickerContext = import('./participant-picker.ts').PickerContext;
export type ApiFailure = Error & { status?: number, body?: { error?: string, why?: string } | null };

import { tp } from '../i18n/i18n-pure.ts';
import { api, clear, h, doSessionName, toolName } from '../core/core.ts';
import {
  agentName, approvalBody, approvalRequested, launchSentence,
} from '../machines/machines-pure.ts';
import { confirmableRefusal, confirmationsOf } from './participant-picker-pure.ts';
import { avatar, isHumanType } from './participant-picker-cards.ts';
import { launchRefusalText } from './spawn-refusal-pure.ts';

function chip(ctx: PickerContext, l: Line) {
  const c: import('./participant-picker-pure.ts').CandidateRow = l.c || { agent_type: null };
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

function launched(ctx: PickerContext, l: Line) {
  ctx.withdraw(l.id);
  if (ctx.opts.onLaunched) ctx.opts.onLaunched();
  if (!ctx.lines.length) ctx.close();
}

function requestParts(yesLabel: string) {
  const yes = ((h('button', { class: 'btn primary small', type: 'button', text: yesLabel })) as HTMLButtonElement);
  const no = ((h('button', { class: 'btn small', type: 'button', text: tp('cp.cancel') })) as HTMLButtonElement);
  const state = ((h('span', { class: 'ppl-err', role: 'status' })) as HTMLElement);
  return { yes, no, state };
}

async function approveAndLaunch(ctx: PickerContext, l: Line, { yes, no, state }: ReturnType<typeof requestParts>) {
  const { opts } = ctx;
  const a = l.approval;
  if (!a || !opts.launch) return;
  yes.disabled = no.disabled = true;
  state.textContent = tp('cp.approving');
  try {
    await api('POST', '/api/v3/ui/machines/choices', approvalBody(a));
  } catch (e) {
    const err = (e as ApiFailure);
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
    const err = (e as ApiFailure);
    if (err.status === 401) return;
    const ask = confirmableRefusal(err);
    if (ask) { ctx.askConfirmation(l.id, ask); return; }
    l.approval = approvalRequested(err);
    l.error = launchRefusalText(err, reqBody, !!l.approval) || (err.body && err.body.why) || tp('cp.launch_refused');
    ctx.paintAll();
    return;
  }
  launched(ctx, l);
}

function approvalRequest(ctx: PickerContext, l: Line) {
  const filePath = ((h('div', { class: 'mono cp-dem-path' })) as HTMLElement);
  const parts = requestParts(tp('cp.approve_launch'));
  const { yes, no, state } = parts;
  const who = ((h('div', { class: 'faint cp-dem-help' })) as HTMLElement);
  const el = ((h('div', { class: 'cp-request', role: 'group', 'aria-label': tp('cp.approve_ask') },
    h('div', { class: 'cp-dem-q', text: tp('cp.approve_ask') }), filePath, who,
    h('div', { class: 'ppl-add-act' }, no, yes), state)) as HTMLElement);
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

async function launchConfirmed(ctx: PickerContext, l: Line, { yes, no, state }: ReturnType<typeof requestParts>) {
  const { opts } = ctx;
  if (!l.confirmation || !opts.launch) return;
  yes.disabled = no.disabled = true;
  state.textContent = tp('cp.launching');
  l.confirmed = [...(l.confirmed || []), l.confirmation.flag];
  const reqBody = { ...ctx.launchBody(l), ...confirmationsOf(l.confirmed) };
  try {
    await opts.launch(reqBody);
  } catch (e) {
    const err = (e as ApiFailure);
    if (err.status === 401) return;
    const ask = confirmableRefusal(err);
    if (ask) ctx.askConfirmation(l.id, ask);
    else {
      l.confirmation = null;
      l.error = launchRefusalText(err, reqBody) || (err.body && err.body.why) || tp('cp.launch_refused');
      ctx.paintAll();
    }
    return;
  }
  launched(ctx, l);
}

const CONFIRMATION_WORDS = {
  confirm_exhausted: { ask: 'cp.exhausted_ask', yes: 'cp.exhausted_launch', cancelled: 'cp.cancelled_exhausted' },
  confirm_untested_version: { ask: null, yes: 'cp.untested_launch', cancelled: 'cp.cancelled_untested' },
} as const;

function confirmationRequest(ctx: PickerContext, l: Line) {
  const words = CONFIRMATION_WORDS[l.confirmation?.flag || 'confirm_exhausted'];
  const parts = requestParts(tp(words.yes));
  const { yes, no, state } = parts;
  const el = ((h('div', { class: 'cp-request', role: 'group', 'aria-label': tp(words.ask || words.yes) },
    words.ask ? h('div', { class: 'cp-dem-q', text: tp(words.ask) }) : null,
    h('div', { class: 'faint cp-dem-help', text: l.confirmation?.why || '' }),
    h('div', { class: 'ppl-add-act' }, no, yes), state)) as HTMLElement);
  const update = () => {
    el.hidden = !l.confirmation;
    yes.hidden = !ctx.opts.launch;
    yes.disabled = no.disabled = false;
    state.textContent = '';
  };
  no.addEventListener('click', () => {
    l.confirmation = null;
    l.error = tp(words.cancelled);
    ctx.paintAll();
  });
  yes.addEventListener('click', () => launchConfirmed(ctx, l, parts));
  update();
  return el;
}

function postLine(l: Line) {
  const box = ((h('div', { class: 'fp-line poste' },
    h('div', { class: 'fp-line-t', text: agentName(l.c || { agent_type: null }) || l.ref }))) as HTMLElement);
  if (l.error) box.appendChild(h('div', { class: 'ppl-err cp-error', role: 'alert', text: l.error }));
  return box;
}

function newSessionLine(ctx: PickerContext, l: Line) {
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
    confirmationRequest(ctx, l));
}

export function paintChipsAndDetailed(ctx: PickerContext) {
  const { lines, inside, chips, detailed } = ctx;
  inside.hidden = !lines.length;
  clear(chips);
  lines.forEach((l) => chips.appendChild(chip(ctx, l)));
  clear(detailed);
  for (const l of lines) {
    if (l.state === 'poste') detailed.appendChild(postLine(l));
    else if (l.state === 'nouvelle' && l.open) detailed.appendChild(newSessionLine(ctx, l));
  }
}
