import { api, clear, h, navigate } from '../core/core.ts';
import { registerPoll, unregisterPoll } from '../core/poll.ts';
import { tp } from '../i18n/i18n-pure.ts';
import type { Reply, Routes } from '../../../tests/front/types/api.generated.js';
import { delegationLine, delegationSig, type DelegatedRow, type TeamLaunches } from './delegations-pure.ts';

const POLL = 'thread-delegations';
const REFRESH_MS = 60000;
const unfolded = new Set<number>();
const lastTeam = new Map<number, TeamLaunches | null>();

function readThreadTeam(tid: number): Promise<TeamLaunches | null | undefined> {
  return (api('GET', `/api/v3/ui/threads/${tid}/team`) as Promise<Reply<'GET /api/v3/ui/threads/{thread_id}/team' & keyof Routes>>)
    .catch(() => undefined);
}

function rowEl(row: DelegatedRow): HTMLElement {
  const inner = [
    h('div', { class: 'ppl-l1' }, h('span', { class: 'ppl-name', text: row.name })),
    h('div', { class: 'ppl-l2', text: [row.tool, row.stateLabel].filter(Boolean).join(' · ') }),
  ];
  if (!row.workThread) return h('div', { class: 'ppl' }, ...inner);
  const thread = row.workThread;
  return h('button', { class: 'ppl', type: 'button',
    title: tp('dlg.open_tip', { subject: thread.subject }),
    onclick: () => navigate(`/threads/${thread.id}`) }, ...inner);
}

function paint(body: HTMLElement, team: TeamLaunches | null | undefined): void {
  if (team === undefined) return;
  const line = delegationLine(team);
  const sig = delegationSig(line);
  if (body.dataset.sig === sig) return;
  body.dataset.sig = sig;
  clear(body);
  if (!line) {
    body.appendChild(h('p', { class: 'faint ppl-empty', text: tp('dlg.none') }));
    return;
  }
  body.append(...line.rows.map(rowEl));
  if (line.tails.length) body.appendChild(h('p', { class: 'faint ppl-empty', text: line.tails.join(' · ') }));
}

function follow(tid: number, body: HTMLElement): void {
  const load = () => readThreadTeam(tid).then((team) => {
    if (team === undefined) return;
    lastTeam.set(tid, team);
    if (body.isConnected) paint(body, team);
  });
  void load();
  registerPoll(POLL, () => {
    if (!body.isConnected) { unregisterPoll(POLL); return; }
    void load();
  }, { intervalMs: REFRESH_MS, sse: 'keep', respectHidden: true });
}

export function sessionsFold(tid: number): HTMLElement {
  const open = unfolded.has(tid);
  const body = h('div', { class: 'ppl-group-list', hidden: !open });
  const chevron = h('span', { class: 'ppl-you-chevron', 'aria-hidden': 'true', text: open ? '▾' : '▸' });
  const toggle = h('button', { class: 'ppl-group-title ppl-sessions-toggle', type: 'button', 'aria-expanded': String(open) },
    h('span', { text: tp('dlg.lead') }), chevron);
  toggle.addEventListener('click', () => {
    const next = !unfolded.has(tid);
    if (next) unfolded.add(tid); else unfolded.delete(tid);
    toggle.setAttribute('aria-expanded', String(next));
    chevron.textContent = next ? '▾' : '▸';
    body.hidden = !next;
    if (next) follow(tid, body); else unregisterPoll(POLL);
  });
  if (open) {
    paint(body, lastTeam.get(tid));
    follow(tid, body);
  }
  return h('div', { class: 'ppl-group ppl-sessions' }, toggle, body);
}
