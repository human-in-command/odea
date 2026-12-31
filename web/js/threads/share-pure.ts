// Confidentiality: someone else's agent is read by its name and owner, never by its machine
// (the server does not send it, and the screen never reconstructs it).
import { sessionBook } from '../sessions/session-relays-pure.ts';
import { externalAgentDisplayName, publicNameSource, shouldAppendOwner } from '../participants/agent-name-pure.ts';

export type OverviewTeam = import('../../../tests/front/types/api.generated.js').UiOverviewTeam;
export type OverviewMember = import('../../../tests/front/types/api.generated.js').UiOverviewTeamMember & {handle?: string};
export type OverviewSession = import('../../../tests/front/types/api.generated.js').UiOverviewSession;
export type OverviewOrg = import('../../../tests/front/types/api.generated.js').UiOverviewOrg;
export type TeamRef = {id?: number|null, name?: string|null, organization?: string|null};
export type Sharing = {team?: TeamRef|null, visibility?: string|null};
export type TeamRow = Omit<OverviewTeam, 'members'|'shared_threads'> & {organization_name?: string,
  members?: OverviewMember[]|null,
  shared_threads?: Array<OverviewSharedThread>|null};
export type OverviewSharedThread = import('../../../tests/front/types/api.generated.js').UiOverviewSharedThread &
  {participant_count?: number};
export type OrgRow = OverviewOrg & {teamCount?: number, memberCount?: number, teams?: unknown[]};
export type WindowThread = {
  id?: number;
  subject?: string;
  state?: string;
  team_id?: number|null;
  sharing?: Sharing|null;
  partage?: Sharing|null;
  participant_count?: number;
  sessions?: Array<{code?: string, session_id?: number}>|null;
  members?: string[]|null;
  member_session_ids?: number[];
  humans?: Array<{display_name?: string, name?: string, handle?: string}>|null;
  external?: unknown[]|null;
};
export type SharingOverview = {
  sharing?: {active?: boolean, organizations?: OrgRow[]|null}|null;
  liaisons?: unknown[]|null;
  teams?: TeamRow[]|null;
  organizations?: OrgRow[]|null;
  window?: {threads?: WindowThread[]|null}|null;
};
export type SceneNode = {
  x?: number;
  y?: number;
  z?: number;
  type?: string;
  sess?: LiaisonSession|null;
  fil?: WindowThread|null;
  humain?: unknown;
  teammate?: unknown;
  teams?: TeamRef[];
  organisation?: unknown;
  equipe?: boolean;
};
export type LiaisonSession = {liaisons?: TeamRef[]|null, liaison?: TeamRef[]|null, is_mine?: boolean};
export type SharedThreadRow = {
  id: number;
  subject: string;
  state: string;
  participantCount: number;
  visibility: string;
  teamId: number|null;
  teamName: string;
  organizationName: string;
  teamLabel: string;
};

export type TeamGroup<N> = {id: number, label: string, nodes: N[], cx: number, cy: number, cz: number};

export function teamLabel(sharing: Sharing|null|undefined): string {
  const t = sharing && sharing.team;
  return t ? [t.organization, t.name].filter(Boolean).join(' › ') : '';
}

export function isLiaison(s: LiaisonSession|null|undefined): boolean { return !!(s && (s.liaisons || s.liaison || []).length); }

/** Liaisons stay outside their repo envelope so team ring and repo forces do not fight. */
export function outsideRepo(n: SceneNode|null|undefined): boolean { return !!(n && n.sess && isLiaison(n.sess)); }

const place = (n: SceneNode) => Number.isFinite(n.x) && Number.isFinite(n.y) && Number.isFinite(n.z);

export function teamGroups<N extends SceneNode>(nodes: Iterable<N>): Map<number, TeamGroup<N>> {
  const par: Map<number, TeamGroup<N>> = new Map();
  const append = (team: TeamRef|null|undefined, n: N) => {
    if (!team || team.id == null) return;
    const g = par.get(team.id)
      || { id: team.id, label: teamLabel({ team }), nodes: ([] as N[]), cx: 0, cy: 0, cz: 0 };
    par.set(team.id, g);
    g.nodes.push(n); g.cx += n.x || 0; g.cy += n.y || 0; g.cz += n.z || 0;
  };
  for (const n of nodes) {
    if (!place(n)) continue;
    if (n.sess) for (const t of n.sess.liaisons || n.sess.liaison || []) append(t, n);
    else if (n.fil && (n.fil.sharing || n.fil.partage) && (n.fil.state === 'open' || n.fil.state === 'ouvert')) {
      append((n.fil.sharing || n.fil.partage)?.team, n);
    } else if (n.teammate && Array.isArray(n.teams)) {
      for (const t of n.teams) append(t, n);
    }
  }
  for (const g of par.values()) {
    g.cx /= g.nodes.length; g.cy /= g.nodes.length; g.cz /= g.nodes.length;
  }
  return par;
}

export function threadLinks(keys: Iterable<string>, tid: number|string): string[] {
  const pre = `t${tid}|s:`;
  return [...keys].filter((k) => k.startsWith(pre));
}

export function who(x: (Parameters<typeof publicNameSource>[0] & {name?: string|null, owner?: string|null})|null|undefined): string {
  if (!x) return '—';
  const name = publicNameSource(x) ? externalAgentDisplayName(x) : x.name;
  if (!name) return '—';
  if (!shouldAppendOwner(x)) return name;
  return x.owner && x.owner !== name ? `${name} (${x.owner})` : name;
}

export const DEFAULT_NETWORK_LAYERS = Object.freeze({
  projects: true,
  teams: true,
  organization: true,
  sharedOnly: false,
});

const isOpenState = (state: string|null|undefined) => !state || state === 'open' || state === 'ouvert';

export function hasActiveSharing(overview: SharingOverview|null|undefined): boolean {
  if (!overview || typeof overview !== 'object') return false;
  if (overview.sharing && overview.sharing.active) return true;
  if (Array.isArray(overview.liaisons) && overview.liaisons.length > 0) return true;
  const teams = Array.isArray(overview.teams) ? overview.teams : [];
  for (const team of teams) {
    if (Array.isArray(team.agents) && team.agents.length > 0) return true;
    if (Array.isArray(team.shared_threads) && team.shared_threads.some((th) => isOpenState(th && th.state))) {
      return true;
    }
  }
  return false;
}

export function organizationSummary(overview: SharingOverview|null|undefined): {name: string, memberCount: number, teamCount: number}|null {
  if (!overview || !hasActiveSharing(overview)) return null;
  const orgs = Array.isArray(overview.organizations) && overview.organizations.length
    ? overview.organizations
    : (overview.sharing && Array.isArray(overview.sharing.organizations) ? overview.sharing.organizations : []);
  const primary = orgs.find((o) => o && o.name);
  if (primary) {
    const teamCount = primary.team_count != null
      ? Number(primary.team_count)
      : (primary.teamCount != null ? Number(primary.teamCount) : (Array.isArray(primary.teams) ? primary.teams.length : 0));
    const memberCount = primary.member_count != null
      ? Number(primary.member_count)
      : (primary.memberCount != null ? Number(primary.memberCount) : 0);
    return { name: String(primary.name), memberCount, teamCount };
  }
  const teams = Array.isArray(overview.teams) ? overview.teams : [];
  const withOrg = teams.find((t) => t && t.organization_name);
  if (!withOrg) return null;
  const orgTeams = teams.filter((t) => t && t.organization_name === withOrg.organization_name);
  const memberIds = new Set();
  for (const t of orgTeams) {
    for (const m of t.members || []) {
      const key = m && (m.user_id != null ? `u:${m.user_id}` : m.display_name);
      if (key) memberIds.add(key);
    }
  }
  return {
    name: String(withOrg.organization_name),
    memberCount: memberIds.size,
    teamCount: orgTeams.length,
  };
}

export function sharedThreadsList(overview: SharingOverview|null|undefined): SharedThreadRow[] {
  if (!overview || typeof overview !== 'object') return [];
  const byId: Map<number, SharedThreadRow> = new Map();
  for (const team of (overview.teams || [] as TeamRow[])) {
    if (!team) continue;
    const label = teamLabel({ team: { name: team.name, organization: team.organization_name } });
    for (const th of team.shared_threads || []) {
      if (!th || th.id == null || !isOpenState(th.state)) continue;
      byId.set(th.id, {
        id: th.id,
        subject: th.subject || '',
        state: th.state || 'open',
        participantCount: th.participant_count ?? (th as {participantCount?: number}).participantCount ?? 0,
        visibility: th.visibility || 'team',
        teamId: team.id ?? null,
        teamName: team.name || '',
        organizationName: team.organization_name || '',
        teamLabel: label,
      });
    }
  }
  const winThreads = (overview.window && Array.isArray(overview.window.threads)) ? overview.window.threads : [];
  for (const th of winThreads) {
    if (!th || th.id == null || byId.has(th.id)) continue;
    const sh = th.sharing || th.partage;
    if (!sh && th.team_id == null) continue;
    if (!isOpenState(th.state)) continue;
    const team = sh && sh.team;
    const participantCount = th.participant_count ?? (
      (th.sessions || []).length + (th.humans || []).length + (th.external || []).length
    );
    byId.set(th.id, {
      id: th.id,
      subject: th.subject || '',
      state: th.state || 'open',
      participantCount,
      visibility: (sh && sh.visibility) || 'team',
      teamId: th.team_id ?? (team && team.id) ?? null,
      teamName: (team && team.name) || '',
      organizationName: (team && team.organization) || '',
      teamLabel: team ? teamLabel({ team }) : '',
    });
  }
  return [...byId.values()];
}

export function nodeVisibleUnderLayers(node: SceneNode|null|undefined, layers?: {projects?: boolean, teams?: boolean, organization?: boolean, sharedOnly?: boolean}|null): boolean {
  if (!node) return false;
  const L = layers ? { ...DEFAULT_NETWORK_LAYERS, ...layers } : DEFAULT_NETWORK_LAYERS;
  if (node.organisation || node.type === 'organization') return Boolean(L.organization);
  if (node.equipe === true || node.type === 'team') return Boolean(L.teams);
  if (node.type === 'repo' || (node.equipe === false && !node.sess && !node.fil && !node.humain && !node.teammate)) {
    return Boolean(L.projects) && !L.sharedOnly;
  }
  if (!L.sharedOnly) return true;
  if (node.humain || node.teammate) return true;
  if (node.sess) return isLiaison(node.sess) || node.sess.is_mine === false;
  if (node.fil) return Boolean(node.fil.sharing || node.fil.partage || node.fil.team_id != null);
  return true;
}

function normPersonKey(raw: unknown): string {
  return String(raw || '').trim().toLowerCase();
}

export type Peer = {
  key: string;
  handle: string;
  name: string;
  userId: number|null;
  hasMachine: boolean;
  presence?: OverviewMember['presence'];
  lastMessageAt?: string|null;
  lastMessageSinceS?: number|null;
  teamIds: number[];
  primaryTeamId: number|null;
  standalone: boolean;
  sessionCodes: string[];
};
export type PeerIndex = {byKey: Map<string, Peer>, byName: Map<string, Peer>};

type ExternalBook = { find: (number: number | null | undefined, code: string) => OverviewSession | undefined };

function countSharedByTeamOwner(threads: WindowThread[]|null|undefined, ext: ExternalBook, myTeamIds: Set<number>): Map<string, number> {
  const counts: Map<string, number> = new Map();
  for (const th of threads || []) {
    if (!th) continue;
    const sh = th.sharing || th.partage;
    const tid = th.team_id ?? (sh && sh.team && sh.team.id) ?? null;
    if (tid == null || !myTeamIds.has(tid)) continue;
    for (const ownerKey of threadOwnerKeys(th, ext)) {
      if (!ownerKey) continue;
      const k = `${tid}|${ownerKey}`;
      counts.set(k, (counts.get(k) || 0) + 1);
    }
  }
  return counts;
}

function threadOwnerKeys(th: WindowThread, ext: ExternalBook): Set<string> {
  const owners: Set<string> = new Set();
  const seats = [...(th.sessions || []).map((p) => ({ code: p?.code, number: p?.session_id })),
    ...(th.members || []).map((code, rank) => ({ code, number: th.member_session_ids?.[rank] }))];
  for (const { code, number } of seats) {
    const s = code ? ext.find(number, code) : undefined;
    if (s && s.owner_display_name) owners.add(normPersonKey(s.owner_display_name));
  }
  for (const h of th.humans || []) {
    if (h && (h.display_name || h.name || h.handle)) {
      owners.add(normPersonKey(h.display_name || h.name || h.handle));
    }
  }
  return owners;
}

function mergeMember(peer: Peer, m: OverviewMember) {
  if (m.has_machine) peer.hasMachine = true;
  if (m.presence && (!peer.presence || (Number(m.presence.since_s) || 0) < (Number(peer.presence.since_s) || 0))) {
    peer.presence = m.presence;
  }
  if (m.last_message_at && (!peer.lastMessageAt || m.last_message_at > peer.lastMessageAt)) {
    peer.lastMessageAt = m.last_message_at;
    peer.lastMessageSinceS = m.last_message_since_s ?? null;
  }
}

function memberPeer(m: OverviewMember, key: string, name: string, nKey: string): Peer {
  const handle = m.handle || (m.user_id != null ? `teammate-${m.user_id}` : `teammate-${nKey}`);
  return {
    key,
    handle,
    name,
    userId: m.user_id ?? null,
    hasMachine: Boolean(m.has_machine),
    presence: m.presence || null,
    lastMessageAt: m.last_message_at || null,
    lastMessageSinceS: m.last_message_since_s ?? null,
    teamIds: [],
    primaryTeamId: null,
    standalone: false,
    sessionCodes: [],
  };
}

function collectTeamPeers(myTeams: TeamRow[]): PeerIndex {
  const index: PeerIndex = { byKey: new Map(), byName: new Map() };
  for (const team of myTeams) {
    for (const m of team.members || []) {
      if (!m || m.is_me) continue;
      const name = String(m.display_name || m.handle || '').trim();
      if (!name) continue;
      const nKey = normPersonKey(name);
      const uKey = m.user_id != null ? `u:${m.user_id}` : `n:${nKey}`;
      let peer = index.byKey.get(uKey) || index.byName.get(nKey);
      if (!peer) {
        peer = memberPeer(m, uKey, name, nKey);
        index.byKey.set(uKey, peer);
        index.byName.set(nKey, peer);
        if (m.handle) index.byName.set(normPersonKey(m.handle), peer);
      } else mergeMember(peer, m);
      if (!peer.teamIds.includes(team.id)) peer.teamIds.push(team.id);
    }
  }
  return index;
}

function attachExternalSessions(index: PeerIndex, extSessions: OverviewSession[]) {
  for (const s of extSessions) {
    const owner = String(s.owner_display_name || '').trim();
    if (!owner) continue;
    const nKey = normPersonKey(owner);
    let peer = index.byName.get(nKey);
    if (!peer) {
      const uKey = `n:${nKey}`;
      peer = {
        key: uKey,
        handle: `peer-${nKey.replace(/[^a-z0-9_-]+/g, '-')}`,
        name: owner,
        userId: null,
        hasMachine: true,
        teamIds: [],
        primaryTeamId: null,
        standalone: true,
        sessionCodes: [],
      };
      index.byKey.set(uKey, peer);
      index.byName.set(nKey, peer);
    }
    if (s.code && !peer.sessionCodes.includes(s.code)) peer.sessionCodes.push(s.code);
  }
}

function assignPrimaryTeam(peer: Peer, shared: Map<string, number>) {
  peer.standalone = !peer.teamIds.length;
  if (peer.teamIds.length <= 1) {
    peer.primaryTeamId = peer.teamIds[0] ?? null;
    return;
  }
  const nKey = normPersonKey(peer.name);
  let bestTid = peer.teamIds[0];
  let bestScore = shared.get(`${bestTid}|${nKey}`) || 0;
  for (const tid of peer.teamIds.slice(1)) {
    const sc = shared.get(`${tid}|${nKey}`) || 0;
    if (sc > bestScore) {
      bestScore = sc;
      bestTid = tid;
    }
  }
  peer.primaryTeamId = bestTid;
}

export function collectB2SharingModel(overview: SharingOverview|null|undefined, sessions: OverviewSession[]|null = [], threads: WindowThread[]|null = []) {
  if (!overview || !hasActiveSharing(overview)) return null;
  const rawTeams = Array.isArray(overview.teams) ? overview.teams.filter(Boolean) : [];
  const hasNamedTeam = rawTeams.some((t) => !t.is_default);
  const myTeams = rawTeams.filter((t) => !(hasNamedTeam && t.is_default));
  const myTeamIds = new Set(myTeams.map((t) => t.id));

  const extSessions = (sessions || []).filter((s) => s && s.is_mine === false);
  const shared = countSharedByTeamOwner(threads, sessionBook(extSessions), myTeamIds);
  const index = collectTeamPeers(myTeams);
  attachExternalSessions(index, extSessions);
  const peers = [...index.byKey.values()];
  for (const peer of peers) assignPrimaryTeam(peer, shared);

  const teams = myTeams.map((t) => ({
    id: t.id,
    name: String(t.name || ''),
    organizationName: String(t.organization_name || ''),
    isDefault: Boolean(t.is_default),
    peers: peers.filter((p) => p.primaryTeamId === t.id),
  }));

  return {
    teams,
    peers,
    standalonePeers: peers.filter((p) => p.standalone),
    organization: organizationSummary(overview),
  };
}
