import { nodeId, participantNodeId, sheetThreads } from './structure-placement-pure.ts';
import type { SheetNode, SheetPlan } from './structure-placement-pure.ts';
import type { Box, Point } from './structure-zoom-pure.ts';

export type Side = 'top' | 'right' | 'bottom' | 'left';
export interface ArrowHead { tip: Point; left: Point; right: Point }
export interface SheetLine {
  thread: string;
  node: string;
  temporary: boolean;
  mayEnter: boolean;
  port: Point;
  head?: ArrowHead;
  path: string;
}

const HEAD_TIP = 5;
const HEAD_BASE = 17;
const HEAD_HALF = 7;
const BEND_SHARE = 0.5;
const BEND_MIN = 24;
const BEND_MAX = 150;

const OUTWARD: Record<Side, Point> = { top: { x: 0, y: -1 }, right: { x: 1, y: 0 }, bottom: { x: 0, y: 1 }, left: { x: -1, y: 0 } };

function facingSide(box: Box, toward: Point, size = { width: 0, height: 0 }): Side {
  const across = toward.x - box.x;
  const down = toward.y - box.y;
  const apartAcross = Math.abs(across) - (box.width + size.width) / 2;
  const apartDown = Math.abs(down) - (box.height + size.height) / 2;
  if (apartDown >= apartAcross) return down < 0 ? 'top' : 'bottom';
  return across < 0 ? 'left' : 'right';
}

function portOn(box: Box, side: Side, share = 0.5): Point {
  const left = box.x - box.width / 2;
  const top = box.y - box.height / 2;
  if (side === 'top' || side === 'bottom') return { x: left + box.width * share, y: side === 'top' ? top : top + box.height };
  return { x: side === 'left' ? left : left + box.width, y: top + box.height * share };
}

function outOf(point: Point, side: Side, distance: number): Point {
  return { x: point.x + OUTWARD[side].x * distance, y: point.y + OUTWARD[side].y * distance };
}

function curve(from: Point, fromSide: Side, to: Point, toSide: Side): string {
  const bend = (side: Side): number => {
    const reach = OUTWARD[side].x ? to.x - from.x : to.y - from.y;
    return Math.max(BEND_MIN, Math.min(BEND_MAX, Math.abs(reach) * BEND_SHARE));
  };
  const first = outOf(from, fromSide, bend(fromSide));
  const second = outOf(to, toSide, bend(toSide));
  const text = (point: Point): string => `${Math.round(point.x * 10) / 10} ${Math.round(point.y * 10) / 10}`;
  return `M${text(from)} C${text(first)} ${text(second)} ${text(to)}`;
}

function headAt(port: Point, side: Side): { head: ArrowHead; start: Point } {
  const start = outOf(port, side, HEAD_BASE);
  const across = { x: -OUTWARD[side].y * HEAD_HALF, y: OUTWARD[side].x * HEAD_HALF };
  return {
    start,
    head: {
      tip: outOf(port, side, HEAD_TIP),
      left: { x: start.x + across.x, y: start.y + across.y },
      right: { x: start.x - across.x, y: start.y - across.y },
    },
  };
}

interface Link { thread: string; temporary: boolean; mayEnter: boolean; arrow: boolean; block: SheetNode; pill: SheetNode; side: Side }

function links(plan: SheetPlan, nodes: ReadonlyMap<string, SheetNode>): Link[] {
  const above = new Map(plan.seats.map((seat) => [nodeId('seat', seat.key), seat.above ? nodeId('seat', seat.above) : 'owner']));
  return sheetThreads(plan).flatMap(({ thread, temporary }) => {
    const pill = nodes.get(nodeId('thread', thread.key));
    if (!pill) return [];
    const joined = thread.participants.filter((participant) => participant.entry === 'present').map(participantNodeId);
    return thread.participants.flatMap((participant) => {
      const id = participantNodeId(participant);
      const block = nodes.get(id);
      if (!block) return [];
      const arrow = !temporary && participant.entry === 'present' && joined.some((other) => above.get(other) === id);
      return [{ thread: thread.key, temporary, mayEnter: participant.entry === 'may_enter', arrow, block, pill, side: facingSide(block, pill, pill) }];
    });
  });
}

function shares(all: readonly Link[]): Map<Link, number> {
  const groups = new Map<string, Link[]>();
  for (const link of all) {
    if (link.block.kind !== 'seat') continue;
    const group = `${link.block.id} ${link.side}`;
    groups.set(group, [...(groups.get(group) || []), link]);
  }
  const share = new Map<Link, number>();
  for (const group of groups.values()) {
    const along = (link: Link): number => (link.side === 'top' || link.side === 'bottom' ? link.pill.x : link.pill.y);
    [...group].sort((left, right) => along(left) - along(right)).forEach((link, index) => share.set(link, (index + 1) / (group.length + 1)));
  }
  return share;
}

export function sheetLines(plan: SheetPlan, nodes: readonly SheetNode[]): SheetLine[] {
  const all = links(plan, new Map(nodes.map((node) => [node.id, node])));
  const share = shares(all);
  return all.map((link) => {
    const port = portOn(link.block, link.side, share.get(link));
    const pillSide = facingSide(link.pill, link.block, link.block);
    const arrow = link.arrow ? headAt(port, link.side) : undefined;
    return {
      thread: link.thread,
      node: link.block.id,
      temporary: link.temporary,
      mayEnter: link.mayEnter,
      port,
      ...(arrow ? { head: arrow.head } : {}),
      path: curve(arrow?.start || port, link.side, portOn(link.pill, pillSide), pillSide),
    };
  });
}

export function draftLine(from: Box, pointer: Point): { port: Point; path: string } {
  const side = facingSide(from, pointer);
  const port = portOn(from, side);
  const back = ({ top: 'bottom', bottom: 'top', left: 'right', right: 'left' } as const)[side];
  return { port, path: curve(port, side, pointer, back) };
}

export function nodeAt(nodes: readonly SheetNode[], point: Point): SheetNode | undefined {
  return [...nodes].reverse().find((node) => Math.abs(point.x - node.x) <= node.width / 2 && Math.abs(point.y - node.y) <= node.height / 2);
}
