// @ts-check
/*
 * Odea v2 — interface, share-pure.js:
 * shared activity, visible to the owner: nothing transparent nor invisible, without
 * notification. In the Network view, an "Organization › Team" ring surrounds the liaison and
 * the open shared threads (on the pattern of repository envelopes) and the liaison's line
 * animates when a message passes, even written by someone else's agent; the availability
 * card says what the agent did in the team (announcements made or taken: who, when, state,
 * link).
 *
 * Without an availability, none of this appears: the server marks no thread (`partage` null)
 * nor session (`liaison` empty). Someone else's agent is read by its name and owner, never
 * by its machine (the server does not send it).
 *
 * Pure logic, no imports (neither DOM nor network): unit tests in
 * tests/front/threads/thread-sharing.test.mjs. Rendering: network.js, network-scene.js, app.js (real-time
 * balls), layouts.js (card).
 */

import { externalAgentDisplayName, publicNameSource, shouldAppendOwner } from '../participants/agent-name-pure.js';

/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewTeam} OverviewTeam */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewTeamMember & {handle?: string}} OverviewMember */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewSession} OverviewSession */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewOrg} OverviewOrg */
/**
 * The team of a thread or of a liaison; only its names are read here.
 * @typedef {{id?: number|null, name?: string|null, organization?: string|null}} TeamRef
 * @typedef {{team?: TeamRef|null, visibility?: string|null}} Sharing
 *
 * The team fields the screens read: `organization_name` is read beside the generated
 * `organization`.
 * @typedef {Omit<OverviewTeam, 'members'|'shared_threads'> & {organization_name?: string,
 *   members?: OverviewMember[]|null,
 *   shared_threads?: Array<OverviewSharedThread>|null}} TeamRow
 * @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewSharedThread &
 *   {participant_count?: number}} OverviewSharedThread
 * @typedef {OverviewOrg & {teamCount?: number, memberCount?: number, teams?: unknown[]}} OrgRow
 *
 * A thread of the overview window; `partage` and the string state `ouvert` are the older
 * spellings still accepted.
 * @typedef {object} WindowThread
 * @property {number} [id]
 * @property {string} [subject]
 * @property {string} [state]
 * @property {number|null} [team_id]
 * @property {Sharing|null} [sharing]
 * @property {Sharing|null} [partage]
 * @property {number} [participant_count]
 * @property {Array<{code?: string}>|null} [sessions]
 * @property {string[]|null} [members]
 * @property {Array<{display_name?: string, name?: string, handle?: string}>|null} [humans]
 * @property {unknown[]|null} [external]
 *
 * @typedef {object} SharingOverview
 * @property {{active?: boolean, organizations?: OrgRow[]|null}|null} [sharing]
 * @property {unknown[]|null} [liaisons]
 * @property {TeamRow[]|null} [teams]
 * @property {OrgRow[]|null} [organizations]
 * @property {{threads?: WindowThread[]|null}|null} [window]
 *
 * A node of the Network scene (owned by `network/`), as far as sharing reads it.
 * @typedef {object} SceneNode
 * @property {number} [x]
 * @property {number} [y]
 * @property {number} [z]
 * @property {string} [type]
 * @property {LiaisonSession|null} [sess]
 * @property {WindowThread|null} [fil]
 * @property {unknown} [humain]
 * @property {unknown} [teammate]
 * @property {TeamRef[]} [teams]
 * @property {unknown} [organisation]
 * @property {boolean} [equipe]
 *
 * @typedef {{liaisons?: TeamRef[]|null, liaison?: TeamRef[]|null, is_mine?: boolean}} LiaisonSession
 *
 *
 * @typedef {object} SharedThreadRow
 * @property {number} id
 * @property {string} subject
 * @property {string} state
 * @property {number} participantCount
 * @property {string} visibility
 * @property {number|null} teamId
 * @property {string} teamName
 * @property {string} organizationName
 * @property {string} teamLabel
 */

/**
 * @template N
 * @typedef {{id: number, label: string, nodes: N[], cx: number, cy: number, cz: number}} TeamGroup
 */

/**
 * "Essai › Recette"; '' without a team.
 * @param {Sharing|null|undefined} sharing
 * @returns {string}
 */
export function teamLabel(sharing) {
  const t = sharing && sharing.team;
  return t ? [t.organization, t.name].filter(Boolean).join(' › ') : '';
}

/**
 * A liaison session: it holds an active availability.
 * @param {LiaisonSession|null|undefined} s
 * @returns {boolean}
 */
export function isLiaison(s) { return !!(s && (s.liaisons || s.liaison || []).length); }

/**
 * A liaison stays outside the envelope of its repository: it has its team ring, two forces
 * do not fight over it.
 * @param {SceneNode|null|undefined} n
 * @returns {boolean}
 */
export function outsideRepo(n) { return !!(n && n.sess && isLiaison(n.sess)); }

const place = (/** @type {SceneNode} */ n) => Number.isFinite(n.x) && Number.isFinite(n.y) && Number.isFinite(n.z);

/**
 * The placed nodes of each team: its liaison sessions and its open shared threads. Key: the
 * team id; value: label, nodes, center (average). No availability: no entry.
 * @template {SceneNode} N
 * @param {Iterable<N>} nodes
 * @returns {Map<number, TeamGroup<N>>}
 */
export function teamGroups(nodes) {
  /** @type {Map<number, TeamGroup<N>>} */
  const par = new Map();
  const append = (/** @type {TeamRef|null|undefined} */ team, /** @type {N} */ n) => {
    if (!team || team.id == null) return;
    const g = par.get(team.id)
      || { id: team.id, label: teamLabel({ team }), nodes: /** @type {N[]} */ ([]), cx: 0, cy: 0, cz: 0 };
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

/**
 * The keys of the lines from my sessions to thread `tid` ("t<id>|s:…"): the ball of an
 * external message starts on the liaison line.
 * @param {Iterable<string>} keys
 * @param {number|string} tid
 * @returns {string[]}
 */
export function threadLinks(keys, tid) {
  const pre = `t${tid}|s:`;
  return [...keys].filter((k) => k.startsWith(pre));
}

/**
 * "Billing Platform · Claude Code (Alice)" or localized neutral fallback without duplicating owner.
 * @param {(Parameters<typeof publicNameSource>[0] & {name?: string|null, owner?: string|null})|null|undefined} x
 * @returns {string}
 */
export function who(x) {
  if (!x) return '—';
  const name = publicNameSource(x) ? externalAgentDisplayName(x) : x.name;
  if (!name) return '—';
  if (!shouldAppendOwner(x)) return name;
  return x.owner && x.owner !== name ? `${name} (${x.owner})` : name;
}

/** Default visibility toggles for the Network view sharing layers. */
export const DEFAULT_NETWORK_LAYERS = Object.freeze({
  projects: true,
  teams: true,
  organization: true,
  sharedOnly: false,
});

const isOpenState = (/** @type {string|null|undefined} */ state) => !state || state === 'open' || state === 'ouvert';

/**
 * True iff the overview actually has active sharing: server flag, at least one liaison,
 * or at least one team with shared agents or open shared threads. Solo users get false.
 * @param {SharingOverview|null|undefined} overview
 * @returns {boolean}
 */
export function hasActiveSharing(overview) {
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

/**
 * Active organization summary for the Network view halo, or null when nothing is shared
 * or no organization metadata is present.
 * @param {SharingOverview|null|undefined} overview
 * @returns {{name: string, memberCount: number, teamCount: number}|null}
 */
export function organizationSummary(overview) {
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

/**
 * Collects open shared team threads across `overview.teams` (and `overview.window.threads`
 * as fallback), deduplicated by thread id, for the Network "Shared threads" panel.
 * @param {SharingOverview|null|undefined} overview
 * @returns {SharedThreadRow[]}
 */
export function sharedThreadsList(overview) {
  if (!overview || typeof overview !== 'object') return [];
  /** @type {Map<number, SharedThreadRow>} */
  const byId = new Map();
  for (const team of /** @type {TeamRow[]} */ (overview.teams || [])) {
    if (!team) continue;
    const label = teamLabel({ team: { name: team.name, organization: team.organization_name } });
    for (const th of team.shared_threads || []) {
      if (!th || th.id == null || !isOpenState(th.state)) continue;
      byId.set(th.id, {
        id: th.id,
        subject: th.subject || '',
        state: th.state || 'open',
        participantCount: th.participant_count ?? /** @type {{participantCount?: number}} */ (th).participantCount ?? 0,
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

/**
 * Whether a scene node or envelope is visible under the active Network layer toggles.
 * When `sharedOnly` is enabled, keeps team rings, organization halo (if enabled), liaison
 * sessions, shared threads, and human/teammate nodes; hides private repos, private sessions,
 * and private threads.
 * @param {SceneNode|null|undefined} node
 * @param {{projects?: boolean, teams?: boolean, organization?: boolean, sharedOnly?: boolean}|null} [layers]
 * @returns {boolean}
 */
export function nodeVisibleUnderLayers(node, layers) {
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

/** @param {unknown} raw @returns {string} */
function normPersonKey(raw) {
  return String(raw || '').trim().toLowerCase();
}

/**
 * A person of my teams, or the owner of an external session, placed once in the scene.
 * @typedef {object} Peer
 * @property {string} key
 * @property {string} handle
 * @property {string} name
 * @property {number|null} userId
 * @property {boolean} hasMachine
 * @property {OverviewMember['presence']} [presence]
 * @property {string|null} [lastMessageAt]
 * @property {number|null} [lastMessageSinceS]
 * @property {number[]} teamIds
 * @property {number|null} primaryTeamId
 * @property {boolean} standalone
 * @property {string[]} sessionCodes
 *
 * @typedef {{byKey: Map<string, Peer>, byName: Map<string, Peer>}} PeerIndex
 */

/**
 * Shared threads per `teamId|normalizedOwnerName`, for the primary-team tie-break.
 * @param {WindowThread[]|null|undefined} threads
 * @param {Map<string, OverviewSession>} extByCode
 * @param {Set<number>} myTeamIds
 * @returns {Map<string, number>}
 */
function countSharedByTeamOwner(threads, extByCode, myTeamIds) {
  /** @type {Map<string, number>} */
  const counts = new Map();
  for (const th of threads || []) {
    if (!th) continue;
    const sh = th.sharing || th.partage;
    const tid = th.team_id ?? (sh && sh.team && sh.team.id) ?? null;
    if (tid == null || !myTeamIds.has(tid)) continue;
    for (const ownerKey of threadOwnerKeys(th, extByCode)) {
      if (!ownerKey) continue;
      const k = `${tid}|${ownerKey}`;
      counts.set(k, (counts.get(k) || 0) + 1);
    }
  }
  return counts;
}

/**
 * Who else takes part in a thread: owners of its external sessions and its humans.
 * @param {WindowThread} th
 * @param {Map<string, OverviewSession>} extByCode
 * @returns {Set<string>}
 */
function threadOwnerKeys(th, extByCode) {
  /** @type {Set<string>} */
  const owners = new Set();
  const codes = [...(th.sessions || []).map((p) => p && p.code), ...(th.members || [])];
  for (const code of codes) {
    const s = code ? extByCode.get(code) : undefined;
    if (s && s.owner_display_name) owners.add(normPersonKey(s.owner_display_name));
  }
  for (const h of th.humans || []) {
    if (h && (h.display_name || h.name || h.handle)) {
      owners.add(normPersonKey(h.display_name || h.name || h.handle));
    }
  }
  return owners;
}

/**
 * Takes into the peer what another membership of the same person knows better.
 * @param {Peer} peer
 * @param {OverviewMember} m
 */
function mergeMember(peer, m) {
  if (m.has_machine) peer.hasMachine = true;
  if (m.presence && (!peer.presence || (Number(m.presence.since_s) || 0) < (Number(peer.presence.since_s) || 0))) {
    peer.presence = m.presence;
  }
  if (m.last_message_at && (!peer.lastMessageAt || m.last_message_at > peer.lastMessageAt)) {
    peer.lastMessageAt = m.last_message_at;
    peer.lastMessageSinceS = m.last_message_since_s ?? null;
  }
}

/**
 * @param {OverviewMember} m
 * @param {string} key
 * @param {string} name
 * @param {string} nKey
 * @returns {Peer}
 */
function memberPeer(m, key, name, nKey) {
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

/**
 * All teammates across my teams, deduplicated by user_id or normalized name.
 * @param {TeamRow[]} myTeams
 * @returns {PeerIndex}
 */
function collectTeamPeers(myTeams) {
  /** @type {PeerIndex} */
  const index = { byKey: new Map(), byName: new Map() };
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

/**
 * Attaches external sessions to their owner peer; creates a standalone peer outside my teams.
 * @param {PeerIndex} index
 * @param {OverviewSession[]} extSessions
 */
function attachExternalSessions(index, extSessions) {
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

/**
 * Assigns a peer once to a single primary team (most shared threads with me, else first).
 * @param {Peer} peer
 * @param {Map<string, number>} shared
 */
function assignPrimaryTeam(peer, shared) {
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

/**
 * Builds the normalized sharing model for the 3D Network perimeter layout:
 * - `teams`: only teams the current user belongs to (excluding the implicit default team
 *   when named teams exist), each with its assigned non-duplicated peers;
 * - `peers`: every other person (teammates + cross-team peers owning an external session),
 *   placed once in their primary team (most shared threads with me, else first team), or
 *   marked `standalone: true` when they belong to none of my teams;
 * - `organization`: active organization summary (`{ name }` or null).
 * Returns null when sharing is inactive (solo mode stays untouched).
 * @param {SharingOverview|null|undefined} overview
 * @param {OverviewSession[]|null} [sessions]
 * @param {WindowThread[]|null} [threads]
 */
export function collectB2SharingModel(overview, sessions = [], threads = []) {
  if (!overview || !hasActiveSharing(overview)) return null;
  const rawTeams = Array.isArray(overview.teams) ? overview.teams.filter(Boolean) : [];
  const hasNamedTeam = rawTeams.some((t) => !t.is_default);
  const myTeams = rawTeams.filter((t) => !(hasNamedTeam && t.is_default));
  const myTeamIds = new Set(myTeams.map((t) => t.id));

  // Map external sessions by code.
  const extSessions = (sessions || []).filter((s) => s && s.is_mine === false);
  /** @type {Map<string, OverviewSession>} */
  const extByCode = new Map();
  for (const s of extSessions) {
    if (s.code) extByCode.set(s.code, s);
  }

  const shared = countSharedByTeamOwner(threads, extByCode, myTeamIds);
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
