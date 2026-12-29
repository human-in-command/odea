import { api, clear, h, navigate } from '../core/core.ts';
import { registerPoll, unregisterPoll } from '../core/poll.ts';
import { ribbonOverflowState } from '../plans/account-quota-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';
import type { Reply, Routes } from '../../../tests/front/types/api.generated.js';
import { delegationLine, delegationSig, type DelegatedRow, type TeamLaunches } from './delegations-pure.ts';

const POLL = 'thread-delegations';
const REFRESH_MS = 60000;
const observers = new WeakMap<HTMLElement, ResizeObserver>();

export function threadDelegationsZone(): HTMLElement {
  return h('div', { class: 'th-delegations', hidden: true, role: 'group', 'aria-label': tp('dlg.aria') });
}

function readThreadTeam(tid: number): Promise<TeamLaunches | null | undefined> {
  return (api('GET', `/api/v3/ui/threads/${tid}/team`) as Promise<Reply<'GET /api/v3/ui/threads/{thread_id}/team' & keyof Routes>>)
    .catch(() => undefined);
}

function rowEl(row: DelegatedRow): HTMLElement {
  const text = [row.name, row.tool, row.stateLabel].filter(Boolean).join(' · ');
  const cls = 'th-dlg-row' + (row.busy ? ' busy' : '');
  if (!row.workThread) return h('span', { class: cls, text });
  const thread = row.workThread;
  return h('button', { class: cls, type: 'button', text,
    title: tp('dlg.open_tip', { subject: thread.subject }),
    onclick: () => navigate(`/threads/${thread.id}`) });
}

function syncOverflow(wrap: HTMLElement, track: HTMLElement, prev: HTMLButtonElement, next: HTMLButtonElement): void {
  const s = ribbonOverflowState({ scrollLeft: track.scrollLeft, scrollWidth: track.scrollWidth, clientWidth: track.clientWidth });
  wrap.dataset.overflowLeft = String(s.canScrollLeft);
  wrap.dataset.overflowRight = String(s.canScrollRight);
  prev.disabled = !s.canScrollLeft;
  next.disabled = !s.canScrollRight;
}

function scrollerEl(zone: HTMLElement, rows: HTMLElement[]): HTMLElement {
  const track = h('div', { class: 'th-dlg-rows' }, ...rows) as HTMLElement;
  const arrow = (dir: number, text: string, label: string) => h('button', {
    class: 'th-dlg-arrow ' + (dir < 0 ? 'prev' : 'next'), type: 'button', text,
    'aria-label': label,
    onclick: () => track.scrollBy({ left: dir * track.clientWidth * 0.8, behavior: 'smooth' }),
  }) as HTMLButtonElement;
  const prev = arrow(-1, '‹', tp('dlg.scroll_prev'));
  const next = arrow(1, '›', tp('dlg.scroll_next'));
  const wrap = h('div', { class: 'th-dlg-wrap' }, prev, track, next) as HTMLElement;
  const sync = () => syncOverflow(wrap, track, prev, next);
  track.addEventListener('scroll', sync, { passive: true });
  if (typeof ResizeObserver !== 'undefined') {
    const observer = new ResizeObserver(sync);
    observer.observe(track);
    observers.set(zone, observer);
  }
  requestAnimationFrame(sync);
  return wrap;
}

function rowsOf(zone: HTMLElement): HTMLElement | null {
  return zone.querySelector<HTMLElement>('.th-dlg-rows');
}

export function setThreadDelegations(zone: HTMLElement, team: TeamLaunches | null | undefined): void {
  if (team === undefined) return;
  const line = delegationLine(team);
  const sig = delegationSig(line);
  if (zone.dataset.sig === sig) return;
  zone.dataset.sig = sig;
  observers.get(zone)?.disconnect();
  observers.delete(zone);
  const scrolled = rowsOf(zone)?.scrollLeft ?? 0;
  clear(zone);
  zone.hidden = !line;
  if (!line) return;
  const scroller = line.rows.length ? [scrollerEl(zone, line.rows.map(rowEl))] : [];
  zone.append(
    h('span', { class: 'th-dlg-lead', text: tp('dlg.lead') }),
    ...scroller,
    ...line.tails.map((text) => h('span', { class: 'th-dlg-tail', text })));
  const track = rowsOf(zone);
  if (track) track.scrollLeft = scrolled;
}

export function followThreadTeam(tid: number, zone: HTMLElement, stale: () => boolean): void {
  const load = () => readThreadTeam(tid).then((team) => { if (!stale()) setThreadDelegations(zone, team); });
  void load();
  registerPoll(POLL, () => {
    if (stale() || !zone.isConnected) { unregisterPoll(POLL); return; }
    void load();
  }, { intervalMs: REFRESH_MS, sse: 'keep', respectHidden: true });
}
