// @ts-check
/*
 * Odea v2 — machines-tool-version-pure.js: whether the version of a tool on a machine was
 * tested with Odea (#1723). The server gives `compat_status` and the tested range of each
 * installation; this module turns them into the note the Tools tab shows next to the version.
 * It informs and never blocks a launch.
 *
 * Pure logic: neither DOM nor i18n. The caller translates the keys and fills the arguments.
 */

/**
 * The closed list of statuses the server sends (`shared/apiv3`, CompatStatus).
 * `supported` and `unknown` add nothing to the screen.
 */
export const COMPAT = Object.freeze({
  SUPPORTED: 'supported',
  UNTESTED_NEWER: 'untested_newer',
  UNSUPPORTED_OLDER: 'unsupported_older',
  UNKNOWN: 'unknown',
});

/**
 * @typedef {object} ToolVersionNote
 * @property {'newer' | 'older'} kind  faint "newer than tested", or warning "too old, update it"
 * @property {string} labelKey         i18n key of the short label
 * @property {string} tipKey           i18n key of the tooltip
 * @property {Record<string, string>} tipArgs  arguments of the tooltip (the tested range or the oldest tested version)
 */

/**
 * The note for one installation, or null when nothing is shown: a status outside the closed
 * list, a missing version (nothing observed to compare), or the normal and unknown cases.
 * A missing bound of the tested range keeps the note and drops the range from its tooltip.
 *
 * @param {{status?: string | null, version?: string | null, min?: string | null, max?: string | null}} t
 * @returns {ToolVersionNote | null}
 */
export function toolVersionNote(t) {
  const status = t.status || '';
  if (!t.version) return null;
  const min = (t.min || '').trim();
  const max = (t.max || '').trim();
  if (status === COMPAT.UNTESTED_NEWER) {
    return min && max
      ? { kind: 'newer', labelKey: 'machines.tool_newer', tipKey: 'machines.tool_newer_tip', tipArgs: { min, max } }
      : { kind: 'newer', labelKey: 'machines.tool_newer', tipKey: 'machines.tool_newer_tip_open', tipArgs: {} };
  }
  if (status === COMPAT.UNSUPPORTED_OLDER) {
    return min
      ? { kind: 'older', labelKey: 'machines.tool_older', tipKey: 'machines.tool_older_tip', tipArgs: { min } }
      : { kind: 'older', labelKey: 'machines.tool_older', tipKey: 'machines.tool_older_tip_open', tipArgs: {} };
  }
  return null;
}
