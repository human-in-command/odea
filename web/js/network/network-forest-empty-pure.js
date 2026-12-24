// @ts-check
/**
 * @param {{ webgl: boolean, sessions: number, historyFailed: boolean }} state
 * @returns {string | null}
 */
export function emptyNoteOf({ webgl, sessions, historyFailed }) {
  if (!webgl) return 'net.forest_no_webgl';
  if (sessions === 0) return 'net.forest_empty_none';
  if (historyFailed) return 'net.forest_history_failed';
  return null;
}
