// @ts-check
/*
 * Odea v2 — network-g5-vault-pure.js: the hover ellipses of the G5 labels and the vault point of a line between two nodes. It reads nothing of the other G5 modules: layer 0.
 *
 * Pure logic: neither DOM nor network.
 */

/**
 * The screen ellipse of an island (circular ground seen at a slant): center `cx, cy`,
 * half-axes `rx, ry`, and the repository of the island. `repo` is read where labels are
 * compared, so it may be absent.
 * @typedef {{ repo?: string | null, cx: number, cy: number, rx: number, ry: number }} Ellipse
 */

/**
 * A label box in px: left `g`, right `d`, top `h2`, bottom `b`.
 * @typedef {{ g: number, d: number, h2: number, b: number }} LabelBox
 */

/**
 * Is a point inside the ellipse?
 * @param {Ellipse | null | undefined} e
 * @param {number} x
 * @param {number} y
 */
export function insideEllipse(e, x, y) {
  if (!e || !(e.rx > 0) || !(e.ry > 0)) return false;
  const u = (x - e.cx) / e.rx, v = (y - e.cy) / e.ry;
  return u * u + v * v < 1;
}

/**
 * Does a label box (g, d: left, right; h2, b: top, bottom, in px) overflow onto another
 * repository's island? Four corners (inset 3 px) and the center.
 * @param {LabelBox} box
 * @param {Ellipse[]} ellipses
 * @param {string | null | undefined} repo
 */
export function withSomeoneElse(box, ellipses, repo) {
  const pts = [[box.g + 3, box.h2 + 3], [box.d - 3, box.h2 + 3], [box.g + 3, box.b - 3],
    [box.d - 3, box.b - 3], [(box.g + box.d) / 2, (box.h2 + box.b) / 2]];
  return ellipses.some((e) => e.repo !== repo && pts.some(([x, y]) => insideEllipse(e, x, y)));
}
