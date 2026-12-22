// @ts-check
/*
 * Odea v2 — thread-sheet-pure.js:
 * The fingerprints of an open thread sheet: each part of the screen is redrawn only when its
 * fingerprint changes. Pure: no DOM, no network.
 */

/** @typedef {import('../../../tests/front/types/api.generated.js').MessagingThreadDetailResponse} ThreadDetail */
/** @typedef {{author?: {handle?: string|null, session_code?: string|null}|null}} AuthoredMessage */

/**
 * What a change of which calls for a redraw of the whole sheet.
 * @param {{state: string, team_visibility?: string|null}} t
 * @param {boolean} takesPart whether the human takes part
 * @returns {string}
 */
export function threadStruct(t, takesPart) {
  return `${t.state}|${takesPart ? 1 : 0}|${t.team_visibility || ''}`;
}

/**
 * The session codes each handle wrote under, from the loaded messages.
 * @param {Iterable<AuthoredMessage>} messages
 * @returns {Map<string, Set<string>>}
 */
export function codesSessions(messages) {
  /** @type {Map<string, Set<string>>} */
  const codes = new Map();
  for (const m of messages) {
    const a = m.author;
    if (a && a.session_code) {
      const handle = /** @type {string} */ (a.handle);
      const known = codes.get(handle) || new Set();
      known.add(a.session_code);
      codes.set(handle, known);
    }
  }
  return codes;
}

/**
 * The measures of a session the card draws. The generated view does not declare `in_turn`,
 * `stale` nor `value_stale`, read here as before.
 * @param {(NonNullable<ThreadDetail['participants']>[number]['metrics']) & {in_turn?: unknown,
 *   stale?: unknown, value_stale?: unknown}|null} m
 */
function metricsSig(m) {
  return m ? [m.state, m.percent, m.context_used, m.in_turn, m.stale, m.value_stale] : null;
}

/**
 * What the participants card shows.
 * @param {Pick<ThreadDetail, 'participants'|'pending_invites'>} t
 * @param {Map<string, Set<string>>} codes
 * @returns {string}
 */
export function threadParticipantsSig(t, codes) {
  return JSON.stringify([
    (t.participants || []).map((p) => [p.handle, p.name, p.machine, p.agent_type,
      p.repo, p.session_id, p.session_code, p.session_role, p.role, p.warning_code,
      p.launch, p.model, p.effort, p.level, p.requested_level, p.takeover_of,
      metricsSig(p.metrics)]),
    (t.pending_invites || []).map((i) => [i.id, i.target_agent_id, i.target_agent_name,
      i.owner_user_id, i.owner_name, i.requester_handle, !!i.can_decide]),
    [...codes].map(([handle, set]) => [handle, [...set].sort()]),
  ]);
}

/**
 * What the decisions block shows.
 * @param {Pick<ThreadDetail, 'decisions'|'decisions_total'>} t
 * @returns {string}
 */
export function decisionsSig(t) {
  return JSON.stringify([t.decisions_total,
    (t.decisions || []).map((d) => {
      const row = /** @type {typeof d & {session_id?: number|null}} */ (d);
      return [row.id, row.kind, row.text, row.said_by_human,
        row.said_by && row.said_by.name, row.author, row.session_id, row.message_id, row.created_at];
    })]);
}

/**
 * What the details and life log show.
 * @param {ThreadDetail} t
 * @param {string} decisions the decisions fingerprint
 * @returns {string}
 */
export function factsSig(t, decisions) {
  return JSON.stringify([t.created_at, t.created_by, t.last_activity_at, t.access,
    t.mandate, t.human_quote, t.human_name, t.state, t.closed_at, t.closed_reason, t.conclusion,
    t.closed_by, t.archived_at, t.refers_to, decisions]);
}
