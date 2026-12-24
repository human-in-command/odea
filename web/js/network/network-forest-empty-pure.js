// @ts-check
/**
 * @param {{ sessions: number, historyFailed: boolean }} state
 * @returns {string | null}
 */
export function emptyNoteOf({ sessions, historyFailed }) {
  if (sessions === 0) return 'net.forest_empty_none';
  if (historyFailed) return 'net.forest_history_failed';
  return null;
}
