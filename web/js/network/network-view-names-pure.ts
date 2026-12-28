export const NAME_RETURN_WAIT_MS = 700;
export const NAME_GAP_PX = 6;


export type Box = { x: number; y: number; w: number; h: number };
export type NameItem = { id: string; box: Box };

export function nameMayReturn(leftAtMs: number | null | undefined, nowMs: number): boolean {
  return leftAtMs == null || nowMs - leftAtMs >= NAME_RETURN_WAIT_MS;
}

export function boxesOverlap(a: Box, b: Box, gap: number = 0): boolean {
  return a.x < b.x + b.w + gap && b.x < a.x + a.w + gap && a.y < b.y + b.h + gap && b.y < a.y + a.h + gap;
}

export function placeNames(names: NameItem[], leftAt: Record<string, number>, nowMs: number, gap: number = NAME_GAP_PX): string[] {
    const placed: Box[] = [];
    const ids: string[] = [];
  for (const name of names) {
    if (!nameMayReturn(leftAt[name.id], nowMs)) continue;
    if (placed.some((b) => boxesOverlap(b, name.box, gap))) continue;
    placed.push(name.box);
    ids.push(name.id);
  }
  return ids;
}

export function humLabel(x: { name?: string } | null | undefined): string {
  return x && x.name ? x.name.charAt(0).toUpperCase() + x.name.slice(1) : '';
}
