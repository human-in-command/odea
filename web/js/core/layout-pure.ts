const DIRECTION: Record<string, string> = { listen: 'disp.dir_listen', open: 'disp.dir_open', both: 'disp.dir_both' };

export interface Availability {
  id: number;
  direction?: string;
  expires_at?: string | null;
  active?: boolean;
  agent?: { name: string; machine: string };
  team?: { id: number; name: string };
  liaison?: { open: boolean } | null;
}

export interface AgentOption {
  ref?: string;
  name?: string;
  session_id?: number | null;
  owner?: { display_name?: string; login?: string };
  listening?: boolean;
}

export interface TeamParticipant {
  agent_type?: string | null;
  session_role?: string | null;
  session_code?: string | null;
  owner_display_name?: string | null;
  owner?: string | { display_name?: string; login?: string };
  lent_by?: string | null;
  name?: string | null;
  handle?: string | null;
}

export interface PendingInvite {
  id?: number;
  target_agent_id?: number;
  owner_user_id?: number;
  requester_handle?: string;
  owner_name?: string;
  target_agent_name?: string;
  created_at?: string;
  can_decide?: boolean;
}

import { tp } from '../i18n/i18n-pure.ts';
import { instanceParts } from './formats-pure.ts';
import { externalAgentDisplayName, publicNameSource, shouldAppendOwner } from '../participants/agent-name-pure.ts';

export function directionLabel(direction: string): string { return tp(DIRECTION[direction] || DIRECTION.listen); }


/** "31/10/2026 23:30", in Paris time. */
function dayTime(iso: string): string {
  const p = instanceParts(new Date(iso));
  return `${p.day}/${p.month}/${p.year} ${p.hour}:${p.minute}`;
}

export function instanceToIso(local: string | null | undefined): string | null {
  const m = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2})$/.exec(String(local || '').trim());
  if (!m) return null;
  const wanted = Date.UTC(+m[1], +m[2] - 1, +m[3], +m[4], +m[5]);
  let t = wanted;
  // Two passes because the UTC/Paris offset depends on the target instant itself.
  for (let i = 0; i < 2; i += 1) {
    const p = instanceParts(new Date(t));
    t += wanted - Date.UTC(Number(p.year), Number(p.month) - 1, Number(p.day), Number(p.hour), Number(p.minute));
  }
  return new Date(t).toISOString().replace('.000Z', 'Z');
}

export function toLocalField(iso: string | null | undefined): string {
  if (!iso) return '';
  const p = instanceParts(new Date(iso));
  return `${p.year}-${p.month}-${p.day}T${p.hour}:${p.minute}`;
}

const way = (d: string): string => (d in DIRECTION ? d : 'listen');

export function changeBody(availability: Availability, { direction, expiration: expiry }: { direction: string; expiration: string | null }): { direction?: string; expires_at?: string | null } {
  const body: { direction?: string; expires_at?: string | null } = {};
  if (way(direction) !== availability.direction) body.direction = way(direction);
  if (expiry !== toLocalField(availability.expires_at)) body.expires_at = instanceToIso(expiry);
  return body;
}

export function withdrawalText(d: Availability): string {
  return tp('disp.remove_confirm', { eq: d.team ? d.team.name : tp('disp.the_team') });
}

export function stopByDefault(d: Availability): boolean { return !!(d.liaison && d.liaison.open); }

export function liaisonStop(stop: { session_id?: number } | null | undefined, wants: unknown): string | null {
  if (!wants || !stop || !Number.isInteger(stop.session_id)) return null;
  return `/api/v3/ui/sessions/${stop.session_id}/terminate`;
}

export function teamAgentOptions(items: AgentOption[] | null | undefined, alreadyAgents: (string | AgentOption)[] | null | undefined): { ref: string; name: string | undefined; active: boolean; label: string }[] {
  const alreadyNames = new Set();
  const alreadySessionIds = new Set();
  for (const x of alreadyAgents || []) {
    if (typeof x === 'string') {
      if (x.trim()) alreadyNames.add(x.trim().toLowerCase());
    } else if (x && typeof x === 'object') {
      if (x.name) alreadyNames.add(String(x.name).toLowerCase());
      if (x.session_id != null) alreadySessionIds.add(Number(x.session_id));
    }
  }
  return (items || [])
    .filter((a) => {
      if (a.session_id != null && alreadySessionIds.has(Number(a.session_id))) return false;
      if (a.name && alreadyNames.has(String(a.name).toLowerCase())) return false;
      return true;
    })
    .map((a) => {
      const owner = (a.owner && (a.owner.display_name || a.owner.login)) || '';
      const displayName = publicNameSource(a) ? externalAgentDisplayName(a) : a.name;
      const ownerPart = owner && shouldAppendOwner(a) ? ` · ${owner}` : '';
      return { ref: (a.ref as string), name: displayName, active: !!a.listening,
        label: `${displayName}${ownerPart}${a.listening ? '' : tp('disp.not_listening_suffix')}` };
    });
}

export function teamHumanOptions(people: import('../../../tests/front/types/api.generated.js').Reply<'GET /api/v3/ui/people'> | null, teamId: number, alreadyNames?: Iterable<string>) {
  const already = new Set([...(alreadyNames || [])].map((n) => String(n).toLowerCase()));
  for (const o of (people && people.organizations) || []) {
    // Reduced orgs with counts only list no teams.
    if (!('teams' in o)) continue;
    const t = (o.teams || []).find((x) => x.id === teamId);
    if (!t) continue;
    const byLogin = new Map((o.members || []).map((m) => [m.login, m]));
    return (t.members || [])
      .filter((login) => !(byLogin.get(login) || {}).is_me && !already.has(String(login).toLowerCase()))
      .map((login) => {
        const m = byLogin.get(login) || ({} as Partial<import('../../../tests/front/types/api.generated.js').UiPeopleMember>);
        return { ref: `${login}@odea`, active: true, human: true,
          label: m.display_name && m.display_name.toLowerCase() !== login ? `${m.display_name} (${login})` : login };
      });
  }
  return [];
}

// Never expose name@machine, machine, or repo in team thread hovers: other members must not see them.
export function teamParticipantTitle(p: TeamParticipant): string {
  return [p.session_role || p.session_code ? tp('disp.liaison_named', { nom: p.session_role || p.session_code }) : tp('disp.agent_shared'),
    tp('disp.agent_shared_team')].filter((x, i, a) => a.indexOf(x) === i).join('\n');
}

export function expiryLabel(iso: string | null | undefined): string {
  return iso ? tp('disp.until', { d: dayTime(iso) }) : tp('disp.no_expiry');
}

export function lentAgentLines(availabilities: Availability[] | null | undefined, teamId: number) {
  return (availabilities || [])
    .filter(
      (d): d is Availability & { agent: { name: string; machine: string } } => !!(d && d.team && d.team.id === teamId && d.agent),
    )
    .map((d) => ({
      id: d.id,
      name: d.agent.name,
      machine: d.agent.machine,
      direction: d.direction || 'listen',
      expires_at: d.expires_at || null,
      liaisonOpen: !!(d.liaison && d.liaison.open),
      raw: d,
    }))
    .sort((a, b) => a.name.localeCompare(b.name) || a.id - b.id);
}

export function canOpenTeamManage(canManageOrg: unknown, loans: unknown[] | null | undefined): boolean {
  return !!canManageOrg || (loans || []).length > 0;
}

export function hasLoansInTeams(availabilities: Availability[] | null | undefined, teams: { id: number }[] | null | undefined): boolean {
  const ids = new Set((teams || []).map((t) => t && t.id));
  return (availabilities || []).some((d) => d && d.team && ids.has(d.team.id));
}

export function machineLentSummary(machineName: string | null | undefined, availabilities: Availability[] | null | undefined) {
  if (!machineName) return null;
  const items = (availabilities || []).filter(
    (d) => d.agent && d.agent.machine === machineName && d.active !== false,
  );
  if (!items.length) return null;
  const teams = [];
  const seen = new Set();
  for (const d of items) {
    const name = d.team && d.team.name;
    if (name && !seen.has(name)) { seen.add(name); teams.push(name); }
  }
  return { count: items.length, teams, items };
}

export function participantOwnerLabel(participant: TeamParticipant | null | undefined, teamAgentsByName: Map<string, string> | null | undefined): string | null {
  if (!participant) return null;
  if (participant.owner_display_name) return String(participant.owner_display_name);
  if (participant.owner) {
    const o = participant.owner;
    if (typeof o === 'string') return o;
    if (o.display_name || o.login) return String(o.display_name || o.login);
  }
  if (participant.lent_by) return String(participant.lent_by);
  if (teamAgentsByName && typeof teamAgentsByName.get === 'function') {
    const byName = participant.name ? teamAgentsByName.get(String(participant.name).toLowerCase()) : null;
    if (byName) return byName;
    if (participant.handle) {
      const bare = String(participant.handle).split('@')[0].toLowerCase();
      const byHandle = teamAgentsByName.get(bare);
      if (byHandle) return byHandle;
    }
  }
  return null;
}

export function pendingInviteMeta(inv: PendingInvite | null | undefined) {
  if (!inv) return null;
  const rawReq = String(inv.requester_handle || '').trim();
  const requester = (rawReq.includes('@') ? rawReq.split('@')[0] : rawReq) || '—';
  const owner = String(inv.owner_name || '').trim() || '—';
  const agentName = String(inv.target_agent_name || '').trim() || '—';
  return {
    id: inv.id,
    agentId: inv.target_agent_id,
    agentName,
    ownerUserId: inv.owner_user_id,
    owner,
    requester,
    createdAt: inv.created_at || null,
    canDecide: !!inv.can_decide,
    subtitle: tp('ppl.pending_invite_meta', { requester, owner }),
  };
}

export function groupTeamParticipants<P extends TeamParticipant>(
  participants: (P | null | undefined)[] | null | undefined,
  humanType = 'human',
  pendingInvites: PendingInvite[] | null | undefined = [],
) {
  const humans = [];
  const agents = [];
  for (const p of participants || []) {
    if (p && p.agent_type === humanType) humans.push(p);
    else if (p) agents.push(p);
  }
  const pending = (pendingInvites || []).map(pendingInviteMeta).filter(Boolean);
  return { humans, agents, pending };
}
