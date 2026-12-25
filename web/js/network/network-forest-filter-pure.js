// @ts-check

/**
 * @param {Set<string>} chosen
 * @param {boolean} replaying
 * @param {Iterable<[string, string[]]>} kinds
 * @returns {Set<string> | null} matching session codes, or null when no filter is active
 */
export function matchingSessionCodes(chosen, replaying, kinds) {
  if (replaying || chosen.size === 0) return null;
  /** @type {Set<string>} */
  const out = new Set();
  for (const [code, list] of kinds) {
    if (code && list.some((k) => chosen.has(k))) out.add(code);
  }
  return out;
}

/**
 * @param {{ chain: { code: string }[] }[]} columns
 * @param {Set<string> | null} keptSessions
 * @returns {Set<string> | null} kept column root codes, or null when no filter is active
 */
export function keptColumnRoots(columns, keptSessions) {
  if (keptSessions === null) return null;
  /** @type {Set<string>} */
  const out = new Set();
  for (const col of columns) {
    if (col.chain.some((l) => keptSessions.has(l.code))) out.add(col.chain[0].code);
  }
  return out;
}

/**
 * @param {Set<string> | null} kept
 * @returns {string} stable key distinguishing null (no filter) from an empty or populated set
 */
export function filterSignature(kept) {
  return kept === null ? '' : `1:${[...kept].sort().join(',')}`;
}

/**
 * @param {string} rootCode
 * @param {Set<string> | null} keptColumns
 * @returns {boolean} whether the column passes the active filter
 */
export function isColumnKept(rootCode, keptColumns) {
  return !keptColumns || keptColumns.has(rootCode);
}

/**
 * @param {string} rootCode
 * @param {number} focusLit
 * @param {Set<string> | null} keptColumns
 * @param {boolean} hasChoice
 * @returns {number} 0..1 brightness factor combining filter visibility and selection focus
 */
export function columnLit(rootCode, focusLit, keptColumns, hasChoice) {
  if (!keptColumns) return focusLit;
  if (!keptColumns.has(rootCode)) return 0;
  return hasChoice ? focusLit : 1;
}

/**
 * @param {string[]} participants
 * @param {Set<string> | null} keptColumns
 * @returns {boolean} whether at least one participant passes the active filter
 */
export function hasKeptParticipant(participants, keptColumns) {
  return !keptColumns || participants.some((p) => keptColumns.has(p));
}

/**
 * @template {{ thread: number, curves: { people: string[] }[], webs: { people: string[] }[] }} T
 * @template {{ launcher: string, child: string }} B
 * @template {{ root: string }} H
 * @param {{ threads: T[], births: B[], humans: H[] }} discussion
 * @param {Set<string> | null} keptColumns
 * @returns {{ threads: T[], births: B[], humans: H[] }} discussion filtered to messages with at least one kept participant
 */
export function filterDiscussion(discussion, keptColumns) {
  if (!keptColumns) return discussion;
  const births = discussion.births.filter((b) => hasKeptParticipant([b.launcher, b.child], keptColumns));
  const humans = discussion.humans.filter((h) => keptColumns.has(h.root));
  const threads = discussion.threads
    .map((t) => ({
      ...t,
      curves: t.curves.filter((c) => hasKeptParticipant(c.people, keptColumns)),
      webs: t.webs.filter((w) => hasKeptParticipant(w.people, keptColumns)),
    }))
    .filter((t) => t.curves.length > 0 || t.webs.length > 0);
  return { threads, births, humans };
}

/**
 * @param {string | null} pick
 * @param {Set<string> | null} keptColumns
 * @param {{ thread: number, webs: { people: string[] }[] }[]} threads
 * @returns {string | null} current selection if still visible under the filter, else null
 */
export function keptPick(pick, keptColumns, threads) {
  if (!pick || !keptColumns) return pick;
  if (pick.startsWith('thread:')) {
    const id = Number(pick.slice(7));
    return threads.some((t) => t.thread === id && t.webs.some((w) => hasKeptParticipant(w.people, keptColumns))) ? pick : null;
  }
  return keptColumns.has(pick) ? pick : null;
}
