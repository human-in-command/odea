
import { sessionKeys } from '../sessions/session-relays-pure.ts';
import { h } from '../core/core.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { activitySession } from '../activity/activity.ts';
import { sessionBackgroundJob, sessionWorking } from '../activity/activity-pure.ts';
import { pressFilter } from './network-filter-pure.ts';
import { isHibernatedSession } from '../sessions/warm-hibernate-pure.ts';
import type { UiOverviewSession } from '../../../tests/front/types/api.generated.js';

let chosen: Set<string> = new Set();

export function networkFilter(): Set<string> { return chosen; }
export function restoreFilter(kinds: string[]) { chosen = new Set(kinds); }

export function filterKinds(s: UiOverviewSession, seated: Set<string>): string[] {
  const out = [stateKind(s)].filter((k): k is string => k !== null);
  if (sessionKeys(s).some((key) => seated.has(key)) && s.state !== 'ended') out.push('scheduled');
  return out;
}

function stateKind(s: UiOverviewSession): string | null {
  if (isHibernatedSession(s)) return 'hibernated';
  const a = s && s.session_id != null ? activitySession(s.session_id) : null;
  if (sessionWorking(a)) return 'working';
  return sessionBackgroundJob(a) ? 'job' : null;
}

// Buttons disable during replay because filter counts reflect live state only.
export function createFilterBar(cls: string) {
  const choices: [string | null, string, string][] = [[null, 'all', 'net.filter_all'], ['working', 'working', 'net.filter_working'],
    ['job', 'job', 'net.filter_job'], ['hibernated', 'hibernated', 'net.filter_hibernated'],
    ['scheduled', 'scheduled', 'net.filter_scheduled']];
  const buttons = choices.map(([key, count, label]) => {
    const number = h('b');
    const el = h('button', { class: 'gtool', type: 'button', onclick: () => {
      chosen = pressFilter(chosen, key);
      dispatchEvent(new Event('odea:network-filter'));
    } }, h('span', { text: tp(label) }), number) as HTMLButtonElement;
    return { key, count, el, number };
  });
  let shown = '';
  return {
    el: h('div', { class: cls, role: 'group', 'aria-label': tp('net.filter_aria') }, buttons.map((b) => b.el)),
    update(counts: Record<string, number>, replaying: boolean) {
      const sig = [...buttons.map((b) => counts[b.count]), ...chosen, replaying].join('|');
      if (sig === shown) return;
      shown = sig;
      for (const b of buttons) {
        const on = replaying ? b.key === null : b.key === null ? !chosen.size : chosen.has(b.key);
        b.number.textContent = String(counts[b.count]);
        b.el.classList.toggle('on', on);
        b.el.setAttribute('aria-pressed', String(on));
        b.el.disabled = replaying;
      }
    },
  };
}
