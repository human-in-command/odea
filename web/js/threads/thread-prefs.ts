
import { ago, h, HUMAN_TYPE, tag, THREAD_STATE } from '../core/core.ts';
import { accessLabel, accessTooltip } from './access-pure.ts';
import { currentSpaces } from '../core/context-filter.ts';
import { spaceBadgeView, spacesCatalogSig } from '../core/context-filter-pure.ts';
import { t as tr } from '../i18n/i18n.ts';

export type ThreadTeamAliases = {team_id?: number|null, team_name?: string|null, organization_name?: string|null};
export type ThreadDetail = import('../../../tests/front/types/api.generated.js').MessagingThreadDetailResponse & ThreadTeamAliases;
export type ThreadRow = import('../../../tests/front/types/api.generated.js').Apiv3ThreadListItem & ThreadTeamAliases;
export type AnyThread = ThreadDetail|ThreadRow;
export type RailElement = HTMLElement & {__veil?: HTMLElement, __menuBtn?: HTMLElement, __jumpWho?: HTMLElement,
  __jumpDocs?: HTMLElement};
export type TrackedThread = {
  id: number;
  thread: ThreadDetail;
  col: HTMLElement;
  box: HTMLElement;
  stream: HTMLElement & {__stuck?: boolean, __questionRepliedAt?: number};
  fresh: HTMLElement & {__n?: number};
  rail: RailElement;
  access: import('./thread-panels.ts').AccessPanel|null;
  gateway: import('./thread-panels.ts').ActionPanel|null;
  perms: HTMLElement;
  agreements: HTMLElement;
  secrets: HTMLElement;
  bubbles: HTMLElement;
  after: number;
  struct: string;
  questionsStale?: boolean;
  updateQuestions?: (putDown: boolean) => void;
};

export {
  foldedSection,
  saveFold,
  getHumanHandle,
  isTracking,
  keepThread,
  markRead,
  markSeen,
  newPill,
  pin,
  sectionHeader,
  setHuman,
  threadDraft,
  toggleTracking,
  tracked,
  unreadThread,
  waitingLine,
} from './thread-cards.ts';

const STROKES: Record<string, string[]> = {
  retour: ['m15 6-6 6 6 6'],
  points: ['M5 12h.01M12 12h.01M19 12h.01'],
  plus: ['M12 5v14M5 12h14'],
  envoi: ['M12 19V5M6 11l6-6 6 6'],
  qui: ['M9 5.8a3.2 3.2 0 1 1 0 6.4 3.2 3.2 0 0 1 0-6.4Z',
    'M3 19c.9-3 3.2-4.5 6-4.5s5.1 1.5 6 4.5M16 6.5a3 3 0 0 1 0 5.6M18 14.8c1.4.6 2.4 2 3 4.2'],
  reveil: ['M12 6a7 7 0 1 1 0 14 7 7 0 0 1 0-14Z', 'M12 9.5V13l2.5 2M5 4 2.5 6.5M19 4l2.5 2.5'],
  balance: ['M12 4v16M7 20h10M5 8h14M5 8l-2.5 6a3 3 0 0 0 5 0zM19 8l-2.5 6a3 3 0 0 0 5 0z'],
  info: ['M12 3a9 9 0 1 1 0 18 9 9 0 0 1 0-18Z', 'M12 11v6M12 7.5v.5'],
  eclair: ['M13 3 5 14h6l-1 7 8-11h-6z'],
  bas: ['m6 9 6 6 6-6'],
  croix: ['M6 6l12 12M18 6 6 18'],
  ajout: ['M12 21V4', 'M6.5 9.5 12 4l5.5 5.5', 'M4.5 16v4h15v-4'],
};

export function ic(name: string): SVGSVGElement {
  const NS = 'http://www.w3.org/2000/svg';
  const svg = document.createElementNS(NS, 'svg');
  for (const [k, v] of [['viewBox', '0 0 24 24'], ['width', '16'], ['height', '16'],
    ['aria-hidden', 'true'], ['class', `ic ic-${name}`]]) svg.setAttribute(k, v);
  for (const d of STROKES[name]) {
    const p = document.createElementNS(NS, 'path');
    for (const [k, v] of [['d', d], ['fill', 'none'], ['stroke', 'currentColor'],
      ['stroke-width', name === 'points' ? '2.6' : '1.7'], ['stroke-linecap', 'round'],
      ['stroke-linejoin', 'round']]) p.setAttribute(k, v);
    svg.appendChild(p);
  }
  return svg;
}

function spaceHeadPill(t: AnyThread) {
  const badge = spaceBadgeView(t, 'thread-head', currentSpaces());
  if (!badge) return null;
  return h('span', {
    class: 'tag space-tag' + (badge.isAll ? ' is-all' : ''),
    title: badge.tooltip,
    text: badge.label,
  });
}

export function threadTagsSig(t: ThreadDetail) {
  const sp = Array.isArray(t.spaces) ? t.spaces.join(',') : '';
  return `${t.state}|${t.tier}|${t.type}|${t.scope}|${t.team_id}|${t.access}|${t.access_editable}|${t.access_reason}|${sp}|${!!t.all_spaces}|${spacesCatalogSig(currentSpaces())}|${tr('threads.tag_open_access')}`;
}

export function isTeamThread(t: AnyThread|null|undefined) {
  return !!(t && (t.scope === 'team' || t.team_id != null));
}

export function teamScopeLabel(t: AnyThread) {
  const eq = t && t.team;
  const name = eq?.name || (t && t.team_name) || '';
  return name ? tr('threads.team_badge', { nom: name }) : tr('threads.tag_team');
}

export function accessPill(t: AnyThread) {
  if (isTeamThread(t)) return null;
  const lib = accessLabel(t);
  if (!lib) return null;
  const txt = t.access === 'free' ? tr('threads.tag_open_access') : tr('threads.tag_invite_access');
  return tag(txt, 'acces', accessTooltip(t));
}

export function scopePill(t: AnyThread) {
  if (!isTeamThread(t)) return null;
  const eq = t.team;
  const name = eq?.name || t.team_name || '';
  const org = eq?.organization || t.organization_name || '';
  const place = [org, name].filter(Boolean).join(' › ');
  const label = teamScopeLabel(t);
  return tag(label, 'equipe th-team-pill',
    place ? tr('threads.team_tip', { lieu: place }) : tr('threads.team_tip_bare'));
}

export function threadTagsHead(t: ThreadDetail, opts?: {skipScope?: boolean}) {
  const el = h('div', { class: 'head-tags' },
    t.state !== 'open' ? tag(tr('threads.state_' + t.state) || THREAD_STATE[(t.state as keyof typeof THREAD_STATE)] || t.state) : null,
    opts && opts.skipScope ? null : scopePill(t),
    accessPill(t),
    h('span', { class: 'mono', text: `#${t.id}` }),
    spaceHeadPill(t));
  el.dataset.sig = threadTagsSig(t);
  return el;
}

export function threadWithoutAgent(t: AnyThread) {
  return !(t.participants || []).some((p: {agent_type: string}) => p.agent_type !== HUMAN_TYPE);
}

export function iTakePart(t: AnyThread) {
  if (t.scope === 'team') return !!t.me_participant;
  return (t.participants || []).some((p: {agent_type: string}) => p.agent_type === HUMAN_TYPE);
}

export function threadEssence(t: AnyThread) {
  return tr('time.active_ago', { ago: ago(t.last_activity_at) });
}
