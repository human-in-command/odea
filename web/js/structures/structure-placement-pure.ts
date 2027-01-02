import type { Box, Point, Size, ZoomLevel } from './structure-zoom-pure.ts';

export type PlanParty = 'seat' | 'owner' | 'owner_agents' | 'outside';
export interface SheetParticipant { party: PlanParty; seat?: string; entry: 'present' | 'may_enter' }
export interface SheetThread { key: string; goal?: string; participants: readonly SheetParticipant[]; end: { kind: 'never' | 'freely' | 'after_answer' } }
export interface SheetPlan {
  seats: readonly { key: string; above?: string }[];
  threads?: readonly SheetThread[];
  templates?: readonly SheetThread[];
}
export interface SheetLayout { seats?: Record<string, Point>; threads?: Record<string, Point> }
export type NodeKind = 'seat' | 'thread' | Exclude<PlanParty, 'seat'>;
export type SheetNode = Box & { id: string; kind: NodeKind; key: string };

const CARD: Size = { width: 270, height: 166 };
const PARTY: Size = { width: 130, height: 34 };
const partySize = (party: Exclude<PlanParty, 'seat'>, level: ZoomLevel): Size =>
  (party === 'owner_agents' ? { width: level === 'far' ? 280 : 210, height: PARTY.height } : PARTY);
const THREAD: Record<ZoomLevel, { plain: Size; closing: Size }> = {
  far: { plain: { width: 184, height: 38 }, closing: { width: 184, height: 38 } },
  mid: { plain: { width: 270, height: 48 }, closing: { width: 270, height: 60 } },
  near: { plain: { width: 270, height: 56 }, closing: { width: 270, height: 66 } },
};
const THREAD_ROOM: Size = THREAD.near.closing;
const GAP_X = 70;
const GAP_Y = 100;
const CLEARANCE = 16;
const SEARCH_STEP = 20;
const SAVED_MAX = 100_000;

export function nodeId(kind: NodeKind, key = ''): string {
  return key ? `${kind}:${key}` : kind;
}

export function participantNodeId(participant: SheetParticipant): string {
  return participant.party === 'seat' ? nodeId('seat', participant.seat) : nodeId(participant.party);
}

export function sheetThreads(plan: SheetPlan): { thread: SheetThread; temporary: boolean }[] {
  return [
    ...(plan.threads || []).map((thread) => ({ thread, temporary: false })),
    ...(plan.templates || []).map((thread) => ({ thread, temporary: true })),
  ];
}

export function threadSize(thread: SheetThread, level: ZoomLevel): Size {
  const base = THREAD[level][thread.end.kind === 'after_answer' ? 'closing' : 'plain'];
  return level === 'near' && thread.goal ? { width: base.width, height: base.height + 16 } : base;
}

function overlaps(box: Box, other: Box): boolean {
  return Math.abs(box.x - other.x) < (box.width + other.width) / 2 + CLEARANCE
    && Math.abs(box.y - other.y) < (box.height + other.height) / 2 + CLEARANCE;
}

function freeSpot(ideal: Point, size: Size, taken: readonly Box[], floor = -Infinity): Point {
  const free = (point: Point): boolean => point.y >= floor && !taken.some((other) => overlaps({ ...point, ...size }, other));
  if (free(ideal)) return ideal;
  for (let ring = 1; ; ring += 1) {
    const found: Point[] = [];
    for (let step = -ring; step <= ring; step += 1) {
      for (const [across, down] of [[step, ring], [step, -ring], [ring, step], [-ring, step]] as const) {
        const point = { x: ideal.x + across * SEARCH_STEP, y: ideal.y + down * SEARCH_STEP };
        if (free(point)) found.push(point);
      }
    }
    const distance = (point: Point): number => Math.hypot(point.x - ideal.x, point.y - ideal.y);
    const nearest = found.sort((left, right) => distance(left) - distance(right) || right.y - left.y || right.x - left.x)[0];
    if (nearest) return nearest;
  }
}

function savedPoint(saved: Record<string, Point> | undefined, key: string): Point | undefined {
  const point = saved && Object.hasOwn(saved, key) ? saved[key] : undefined;
  const within = (value: number): boolean => Math.abs(value) <= SAVED_MAX;
  return point && within(point.x) && within(point.y) ? { x: point.x, y: point.y } : undefined;
}

function seatTree(seats: SheetPlan['seats']): { order: string[]; parent: Map<string, string>; children: Map<string, string[]> } {
  const above = new Map(seats.map((seat) => [seat.key, seat.above || '']));
  const parent = new Map<string, string>();
  const children = new Map<string, string[]>();
  const loops = (key: string, candidate: string): boolean => {
    for (let next: string | undefined = candidate; next; next = parent.get(next)) if (next === key) return true;
    return false;
  };
  for (const [key, candidate] of above) {
    if (!above.has(candidate) || loops(key, candidate)) continue;
    parent.set(key, candidate);
    children.set(candidate, [...(children.get(candidate) || []), key]);
  }
  const order: string[] = [];
  const visit = (key: string): void => {
    order.push(key);
    for (const child of children.get(key) || []) visit(child);
  };
  for (const key of above.keys()) if (!parent.has(key)) visit(key);
  return { order, parent, children };
}

function tidyTree(tree: ReturnType<typeof seatTree>): Map<string, Point> {
  const widths = new Map<string, number>();
  const rowOf = (children: readonly string[]): number =>
    children.reduce((total, child) => total + (widths.get(child) || 0), GAP_X * Math.max(0, children.length - 1));
  for (const key of [...tree.order].reverse()) widths.set(key, Math.max(CARD.width, rowOf(tree.children.get(key) || [])));
  const points = new Map<string, Point>();
  const lay = (keys: readonly string[], centre: number, depth: number): void => {
    let left = centre - rowOf(keys) / 2;
    for (const key of keys) {
      const width = widths.get(key) || CARD.width;
      points.set(key, { x: left + width / 2, y: depth * (CARD.height + GAP_Y) });
      lay(tree.children.get(key) || [], left + width / 2, depth + 1);
      left += width + GAP_X;
    }
  };
  lay(tree.order.filter((key) => !tree.parent.has(key)), 0, 0);
  return points;
}

function seatPoints(plan: SheetPlan, layout: SheetLayout | undefined, pinned: readonly Box[]): Map<string, Point> {
  const tree = seatTree(plan.seats);
  const saved = new Map<string, Point>();
  for (const key of tree.order) {
    const point = savedPoint(layout?.seats, key);
    if (point) saved.set(key, point);
  }
  const tidy = saved.size ? undefined : tidyTree(tree);
  const points = new Map(saved);
  const taken: Box[] = [...pinned, ...[...saved.values()].map((point) => ({ ...point, ...CARD }))];
  for (const key of tree.order.filter((seat) => !saved.has(seat))) {
    const over = points.get(tree.parent.get(key) || '');
    const bounds = [...points.values()];
    const beside = (tree.children.get(tree.parent.get(key) || '') || []).flatMap((sibling) => points.get(sibling) || [])
      .sort((left, right) => right.x - left.x)[0];
    const ideal = tidy?.get(key) || (over
      ? beside ? { x: beside.x + CARD.width + GAP_X, y: beside.y } : { x: over.x, y: over.y + CARD.height + GAP_Y }
      : { x: Math.max(...bounds.map((point) => point.x)) + CARD.width + GAP_X, y: Math.min(...bounds.map((point) => point.y)) });
    const point = freeSpot(ideal, CARD, taken, !tidy && over ? over.y + CARD.height : undefined);
    points.set(key, point);
    taken.push({ ...point, ...CARD });
  }
  return points;
}

function partyNodes(plan: SheetPlan, seats: ReadonlyMap<string, Point>, taken: Box[], level: ZoomLevel): SheetNode[] {
  const named = new Set(sheetThreads(plan).flatMap(({ thread }) => thread.participants.map((participant) => participant.party)));
  const tops = plan.seats.filter((seat) => !seat.above || !seats.has(seat.above));
  const top = seats.get(tops[0]?.key ?? '') || { x: 0, y: 0 };
  const highest = Math.min(top.y, ...[...seats.values()].map((point) => point.y));
  const y = highest - CARD.height / 2 - GAP_Y - PARTY.height / 2;
  const parties = (['owner', 'owner_agents', 'outside'] as const).filter((party) => party === 'owner' || named.has(party));
  let cursor = top.x - PARTY.width / 2;
  return parties.map((party) => {
    const size = partySize(party, level);
    const point = freeSpot({ x: cursor + size.width / 2, y }, size, taken);
    taken.push({ ...point, ...size });
    cursor = point.x + size.width / 2 + GAP_X;
    return { id: nodeId(party), kind: party, key: '', ...point, ...size };
  });
}

function threadIdeal(thread: SheetThread, plan: SheetPlan, ends: ReadonlyMap<string, SheetNode>): Point {
  const joined = thread.participants.flatMap((participant) => {
    const node = ends.get(participantNodeId(participant));
    return node ? [node] : [];
  });
  const [first, second] = [...joined].sort((left, right) => left.y - right.y);
  if (!first) return { x: 0, y: 0 };
  if (joined.length === 2 && second) {
    const under = plan.seats.find((seat) => nodeId('seat', seat.key) === second.id);
    const above = under?.above ? nodeId('seat', under.above) : 'owner';
    const between = second.y - second.height / 2 - (first.y + first.height / 2);
    if (under && first.id === above && between >= THREAD_ROOM.height) {
      return { x: second.x, y: first.y + first.height / 2 + between / 2 };
    }
  }
  const blocks = joined.filter((node) => node.kind === 'seat');
  const x = joined.reduce((total, node) => total + node.x, 0) / joined.length;
  if (blocks.length < 2) return { x, y: joined.reduce((total, node) => total + node.y, 0) / joined.length };
  return { x, y: Math.min(...blocks.map((node) => node.y)) + CARD.height / 2 + GAP_Y / 2 };
}

export function placeSheet(plan: SheetPlan, layout?: SheetLayout, level: ZoomLevel = 'mid'): SheetNode[] {
  const threads = sheetThreads(plan);
  const held = new Map<string, Point>();
  for (const { thread } of threads) {
    const point = savedPoint(layout?.threads, thread.key);
    if (point) held.set(thread.key, point);
  }
  const pinned: Box[] = [...held.values()].map((point) => ({ ...point, ...THREAD_ROOM }));
  const points = seatPoints(plan, layout, pinned);
  const seats: SheetNode[] = plan.seats.flatMap((seat) => {
    const point = points.get(seat.key);
    return point ? [{ id: nodeId('seat', seat.key), kind: 'seat' as const, key: seat.key, ...point, ...CARD }] : [];
  });
  const taken: Box[] = [...seats, ...pinned];
  const parties = partyNodes(plan, points, taken, level);
  const ends = new Map<string, SheetNode>([...seats, ...parties].map((node) => [node.id, node]));
  const span = (thread: SheetThread): number => {
    const across = thread.participants.flatMap((participant) => ends.get(participantNodeId(participant)) || []);
    const level = new Set(across.map((node) => node.y)).size === 1 && across.length > 1;
    return level ? Math.max(...across.map((node) => node.x)) - Math.min(...across.map((node) => node.x)) : 0;
  };
  const free = threads.filter(({ thread }) => !held.has(thread.key)).sort((left, right) => span(left.thread) - span(right.thread));
  for (const { thread } of free) {
    const point = freeSpot(threadIdeal(thread, plan, ends), THREAD_ROOM, taken);
    held.set(thread.key, point);
    taken.push({ ...point, ...THREAD_ROOM });
  }
  const pills: SheetNode[] = threads.map(({ thread }) => (
    { id: nodeId('thread', thread.key), kind: 'thread', key: thread.key, ...held.get(thread.key) as Point, ...threadSize(thread, level) }));
  return [...parties, ...seats, ...pills];
}

export function spotBetween(one: Point, other: Point, nodes: readonly SheetNode[]): Point {
  const middle = { x: (one.x + other.x) / 2, y: (one.y + other.y) / 2 };
  return freeSpot(middle, THREAD_ROOM, nodes);
}

export function sheetLayout(nodes: readonly SheetNode[]): Required<SheetLayout> {
  const pointsOf = (kind: NodeKind): Record<string, Point> =>
    Object.fromEntries(nodes.filter((node) => node.kind === kind).map((node) => [node.key, { x: node.x, y: node.y }]));
  return { seats: pointsOf('seat'), threads: pointsOf('thread') };
}
