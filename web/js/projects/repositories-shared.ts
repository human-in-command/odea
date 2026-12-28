export type ProjectView = import('./repositories-pure.ts').ProjectView;
import { h, when } from '../core/core.ts';
import { tp } from '../i18n/i18n-pure.js';
import { activeMandate } from './repositories-pure.ts';

export function badgeLabel(kind: string) {
  return tp(`repos.badge_${kind}`);
}

export function pill(text: string, tone: string = 'muted') {
  return h('span', { class: `rp-pill rp-tone-${tone}`, text });
}

export function formatDateShort(iso: string | null | undefined) {
  if (!iso) return '—';
  return when(iso) || iso.slice(0, 10);
}

export function renderHostChip(machine: string, online: boolean | undefined, path: string = '') {
  const stateLabel = online ? tp('repos.machine_online') : tp('repos.machine_offline');
  const text = online ? machine : tp('repos.machine_offline_badge', { machine });
  const titleParts = [`${machine} — ${stateLabel}`];
  if (path) titleParts.push(path);
  return h('span', {
    class: `rp-host-chip ${online ? 'rp-host-online' : 'rp-host-offline'}`,
    title: titleParts.join('\n'),
  },
    h('span', { class: 'rp-dot', 'aria-hidden': 'true' }),
    h('span', { class: 'rp-host-name', text }),
  );
}

export function renderMandatePill(repo: Partial<ProjectView>) {
  const m = activeMandate(repo);
  if (!m) return null;
  return h('span', {
    class: 'rp-pill rp-tone-accent',
    title: m.scope,
    text: tp('repos.mandate_badge'),
  });
}

export function renderMatchPill(match: import('./repositories-pure.ts').WhoHandlesMatch | null | undefined) {
  if (!match) return null;
  if (match.kind === 'handles') return pill(tp('repos.match_handles'), 'live');
  if (match.kind === 'referred') {
    const by = (match.referred_by || []).join(', ');
    return pill(by ? tp('repos.match_referred', { by }) : tp('repos.match_referred_short'), 'accent');
  }
  if (match.kind === 'out_of_scope') return pill(tp('repos.match_out_of_scope'), 'muted');
  return null;
}
