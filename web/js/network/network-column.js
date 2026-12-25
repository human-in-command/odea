
import { paletteScene } from './network-palette.js';
import { DA } from './network-style.js';
import { isHibernatedSession } from '../sessions/warm-hibernate-pure.js';

/**
 * @typedef {import('./network-style-3d.js').Lib3d} Lib3d
 * @typedef {{colonne?: Lib3d, aretes: Lib3d, sph: Lib3d, socle?: Lib3d, extras?: {obj: Lib3d}[],
 *   unite?: import('./network-style-3d.js').Unit|null, travaille?: boolean, dim?: boolean,
 *   colPeinte?: string,
 *   n?: {sess?: Parameters<typeof isHibernatedSession>[0] & {state?: string}}}} ColumnVisual
 *
 * @param {ColumnVisual} v @param {string} state @param {boolean} [bare]
 */
export function paintColumn(v, state, bare = false) {
  const gleam = v.extras && v.extras[3] && v.extras[3].obj;
  if (!v.colonne) return;
  const off = state === 'injoignable';
  const sess = v.n && v.n.sess;
  const hib = !!sess && (isHibernatedSession(sess) || sess.state === 'hibernated');
  const ended = !!(sess && sess.state === 'ended');
  const col = off ? (ended ? paletteScene().sessionEteinte : paletteScene().repos) : v.sph.userData.col;
  if (v.colPeinte !== col) {
    v.colPeinte = col;
    v.colonne.material.color.set(col); v.aretes.material.color.set(col);
    if (gleam) gleam.material.color.set(col);
    if (v.socle) v.socle.material.color.set(col);
  }
  const t = !!v.travaille;
  const lit = t && !v.dim && !hib && !bare;
  // Style units without gardeFut hide the base shaft (kept for hover picking); cast skips union narrowing.
  if (v.unite && !/** @type {any} */ (DA).gardeFut) {
    v.colonne.material.opacity = 0;
    v.unite.peindre(col, t, !!v.dim, off, bare);
    if (v.socle) v.socle.material.opacity = v.dim ? 0.06 : hib ? 0.15 : off ? 0.2 : t ? 0.95 : 0.5;
    if (gleam) { gleam.visible = lit; gleam.material.opacity = paletteScene().additif ? 0.4 : 0.3; }
    return;
  }
  // gardeFut keeps the shaft visible alongside the unit.
  if (v.unite) v.unite.peindre(col, t, !!v.dim, off, bare);
  v.colonne.material.opacity = v.dim ? 0.06 : hib ? 0.22 : ended ? 0.04 : t ? 0.95 : off ? 0.1 : /** @type {any} */ (DA).futRepos;
  v.aretes.material.opacity = v.dim ? 0.08 : hib ? 0.65 : ended ? 0.4 : off ? 0.8 : t ? 1 : 0.95;
  if (v.socle) v.socle.material.opacity = v.dim ? 0.06 : hib ? 0.15 : off ? 0.2 : t ? 0.95 : 0.5;
  if (gleam) { gleam.visible = lit; gleam.material.opacity = paletteScene().additif ? 0.55 : 0.35; }
}
