// @ts-check

/**
 * @typedef {{ repo?: string | null, cx: number, cy: number, rx: number, ry: number }} Ellipse
 */

/**
 * @typedef {{ g: number, d: number, h2: number, b: number }} LabelBox
 */

/**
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
 * @param {LabelBox} box
 * @param {Ellipse[]} ellipses
 * @param {string | null | undefined} repo
 */
export function withSomeoneElse(box, ellipses, repo) {
  const pts = [[box.g + 3, box.h2 + 3], [box.d - 3, box.h2 + 3], [box.g + 3, box.b - 3],
    [box.d - 3, box.b - 3], [(box.g + box.d) / 2, (box.h2 + box.b) / 2]];
  return ellipses.some((e) => e.repo !== repo && pts.some(([x, y]) => insideEllipse(e, x, y)));
}
