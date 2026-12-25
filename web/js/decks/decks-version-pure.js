// @ts-check
/** @typedef {{ since: number, hidden: number[] | null, removed: { id: number, excerpt: string }[] | null }} VersionView */
/** @typedef {{ selectedRound: number | null, heldRound: number | null }} VersionChoice */

/** @param {VersionChoice} state @returns {number | null} */
export function versionAsked({ selectedRound, heldRound }) {
  return selectedRound ?? heldRound;
}

/** @param {string} path @param {number | null | undefined} round @returns {string} */
export function onVersion(path, round) {
  return round ? `${path}?round=${round}` : path;
}

/**
 * The version an open screen keeps when a newer one arrives before this one is answered.
 * @param {{ round?: number, state?: string, answered?: boolean } | null} before
 * @param {{ round?: number }} now
 * @param {VersionChoice & { feedbackSent: boolean }} state
 * @returns {number | null}
 */
export function versionToHold(before, now, { selectedRound, heldRound, feedbackSent }) {
  if (!before?.round || selectedRound !== null || heldRound !== null) return null;
  if (before.state === 'reviewed' || before.answered || feedbackSent) return null;
  return (now.round || 0) > before.round ? before.round : null;
}

/**
 * The deck read, as the version on the screen: a held version stays open while the next exists.
 * @template {{ round?: number, state?: string }} T
 * @param {T} doc @param {number | null} asked @returns {T}
 */
export function onScreen(doc, asked) {
  if (asked === null) return doc;
  return { ...doc, round: asked, state: doc.state === 'draft' ? 'ready' : doc.state };
}

/**
 * The panels the version shows: a previous version shows all of them.
 * @template {{ id: number }} T
 * @param {T[]} blocks @param {VersionView | null | undefined} view @param {number | null} selected @returns {T[]}
 */
export function shownBlocks(blocks, view, selected) {
  if (selected !== null || !view) return blocks;
  const hidden = new Set(view.hidden || []);
  return blocks.filter((b) => !hidden.has(b.id));
}

/**
 * The line about versions above the panels, or null when there is nothing to say.
 * @param {VersionChoice & { shown: number, newest: number, view?: VersionView | null }} at
 */
export function versionLine({ shown, newest, selectedRound, heldRound, view }) {
  const past = selectedRound !== null;
  const line = {
    previous: shown > 1 ? shown - 1 : null,
    reading: past ? selectedRound : null,
    newer: !past && heldRound !== null && newest > heldRound,
    removed: past ? [] : (view?.removed || []).map((r) => r.excerpt || `#${r.id}`),
  };
  return line.previous || line.reading || line.newer || line.removed.length ? line : null;
}
