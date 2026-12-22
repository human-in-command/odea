/*
 * Odea v2 — page-version-pure.js: whether the server has moved on since this page was loaded.
 *
 * The page keeps the script it was loaded with. When the server answers with another interface
 * version (`GET /api/v3/ui/version`, polled by app.js), the page asks for a reload, but its old
 * script still reads the answers of the new server: a renamed field then shows `undefined` or
 * nothing. Screens that read changed answers check `moved()` before they render, so they keep
 * what they already show until the reload.
 *
 * Pure logic, no imports (neither DOM nor network): unit tests in
 * tests/front/core/page-version.test.mjs.
 */

// @ts-check

/**
 * @typedef {object} PageVersion
 * @property {(version: string) => boolean} observe  records the version the server answers with;
 *   the first one is the version this page was loaded with; true once a different one was seen
 * @property {() => boolean} moved  true from the first observed change on, for good
 */

/**
 * A fresh tracker: nothing observed yet, so nothing has moved.
 * @returns {PageVersion}
 */
export function createPageVersion() {
  /** @type {string | null} */
  let loaded = null;
  let moved = false;
  return {
    observe(version) {
      if (loaded === null) loaded = version;
      else if (version !== loaded) moved = true;
      return moved;
    },
    moved() {
      return moved;
    },
  };
}

/** The tracker of this page, shared by app.js (which observes) and the screens (which read). */
export const pageVersion = createPageVersion();
