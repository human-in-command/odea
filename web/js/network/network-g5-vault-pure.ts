export interface Ellipse { repo?: string | null; cx: number; cy: number; rx: number; ry: number }

export interface LabelBox { g: number; d: number; h2: number; b: number }

export function insideEllipse(e: Ellipse | null | undefined, x: number, y: number) {
  if (!e || !(e.rx > 0) || !(e.ry > 0)) return false;
  const u = (x - e.cx) / e.rx, v = (y - e.cy) / e.ry;
  return u * u + v * v < 1;
}

export function withSomeoneElse(box: LabelBox, ellipses: Ellipse[], repo: string | null | undefined) {
  const pts = [[box.g + 3, box.h2 + 3], [box.d - 3, box.h2 + 3], [box.g + 3, box.b - 3],
    [box.d - 3, box.b - 3], [(box.g + box.d) / 2, (box.h2 + box.b) / 2]];
  return ellipses.some((e) => e.repo !== repo && pts.some(([x, y]) => insideEllipse(e, x, y)));
}
