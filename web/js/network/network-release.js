/*
 * Odea v2 — the user's interface, network-release.js:
 * frees a material once what replaces it has been drawn. The renderer drops a compiled program
 * with its last material: freed at once, the next image compiled it again, at each step of the
 * time bar.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

/** Longer than the slowest image seen while dragging the bar. */
const HELD_MS = 2000;

/** @param {{dispose: () => void}} material */
export function releaseLater(material) {
  setTimeout(() => material.dispose(), HELD_MS);
}
