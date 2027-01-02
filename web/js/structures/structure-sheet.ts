import { h } from '../core/core-dom.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { paintSeat, paintThread } from './structure-card.ts';
import type { LoadBadge } from './structure-figures-pure.ts';
import { draftLine, sheetLines } from './structure-lines-pure.ts';
import { litNodes } from './structure-model-pure.ts';
import type { PlanThread, Seat, StructureView } from './structure-model-pure.ts';
import { placeSheet, sheetThreads, threadSize } from './structure-placement-pure.ts';
import type { SheetNode } from './structure-placement-pure.ts';
import type { Camera, Point, ZoomLevel } from './structure-zoom-pure.ts';

const SVG = 'http://www.w3.org/2000/svg';

export interface Sheet {
  nodes: SheetNode[];
  world: HTMLElement;
  seat(key: string): Seat | undefined;
  thread(key: string): { thread: PlanThread; temporary: boolean | undefined } | undefined;
  box(id: string): HTMLElement | undefined;
  setCamera(camera: Camera): void;
  setLevel(level: ZoomLevel): void;
  setLoads(loads: ReadonlyMap<string, LoadBadge> | null): void;
  select(id: string | null): void;
  redraw(): void;
  draft(from: string, to: Point | null, label: string): void;
}

function shape(tag: string, attributes: Record<string, string>): SVGElement {
  const element = document.createElementNS(SVG, tag);
  for (const [name, value] of Object.entries(attributes)) element.setAttribute(name, value);
  return element;
}

function frame(box: HTMLElement, node: SheetNode): void {
  box.style.setProperty('left', `${node.x - node.width / 2}px`);
  box.style.setProperty('top', `${node.y - node.height / 2}px`);
  box.style.setProperty('width', `${node.width}px`);
  box.style.setProperty('height', `${node.height}px`);
}

function drawLines(plan: StructureView['structure']['plan'], nodes: SheetNode[], links: SVGElement, grips: SVGElement,
  selected: string | null, lit: Set<string> | null): void {
  for (const line of sheetLines(plan, nodes)) {
    const pill = `thread:${line.thread}`;
    const hot = selected === pill || selected === line.node;
    const group = shape('g', { class: `st-line${hot ? ' st-hot' : ''}${lit && !(lit.has(pill) && lit.has(line.node)) ? ' st-dim' : ''}` });
    group.appendChild(shape('path', { class: 'st-halo', d: line.path }));
    group.appendChild(shape('path', { class: `st-stroke${line.temporary ? ' st-dashed' : ''}${line.mayEnter ? ' st-may-enter' : ''}`, d: line.path }));
    if (line.head) {
      const { tip, left, right } = line.head;
      group.appendChild(shape('path', { class: 'st-head-arrow', d: `M${tip.x} ${tip.y} L${left.x} ${left.y} L${right.x} ${right.y}z` }));
    }
    links.appendChild(group);
    const end = shape('g', { class: group.getAttribute('class') || '' });
    end.appendChild(shape('circle', { class: 'st-port', cx: String(line.port.x), cy: String(line.port.y), r: '3.5' }));
    end.appendChild(shape('circle', { class: 'st-grip', cx: String(line.port.x), cy: String(line.port.y), r: '11', 'data-port': line.node }));
    grips.appendChild(end);
  }
}

export function createSheet(view: StructureView, level: ZoomLevel): Sheet {
  const { plan, layout } = view.structure;
  const nodes = placeSheet(plan, layout, level);
  const threads = new Map(sheetThreads(plan).map(({ thread, temporary }) => [thread.key, { thread: thread as PlanThread, temporary }]));
  const seats = new Map(plan.seats.map((seat) => [seat.key, seat]));
  const links = shape('svg', { class: 'st-links', width: '1', height: '1', 'aria-hidden': 'true' });
  const world = h('div', { class: 'st-world' }) as HTMLElement;
  world.appendChild(links);
  const grips = shape('svg', { class: 'st-links st-grips', width: '1', height: '1', 'aria-hidden': 'true' });
  const boxes = new Map<string, HTMLElement>();
  let selected: string | null = null;
  let shownLevel = level;
  let seatLoads: ReadonlyMap<string, LoadBadge> | null = null;

  for (const node of nodes) {
    const party = node.kind !== 'seat' && node.kind !== 'thread';
    const temporary = node.kind === 'thread' && threads.get(node.key)?.temporary;
    const box = h('div', {
      class: `st-node st-${party ? 'party' : node.kind}${node.kind === 'owner' ? ' st-owner' : ''}${temporary ? ' st-temporary' : ''}`,
      dataset: { node: node.id },
      ...(party ? { text: tp(`structures.party_${node.kind}`) } : { tabindex: '0', role: 'button', 'aria-pressed': 'false' }),
    }) as HTMLElement;
    boxes.set(node.id, box);
    world.appendChild(box);
  }

  world.appendChild(grips);

  function paint(): void {
    world.dataset.level = shownLevel;
    for (const node of nodes) {
      const box = boxes.get(node.id);
      if (!box) continue;
      const seat = node.kind === 'seat' ? seats.get(node.key) : undefined;
      const held = node.kind === 'thread' ? threads.get(node.key) : undefined;
      if (seat) paintSeat(box, seat, shownLevel, view.holders, seatLoads?.get(seat.key) || null);
      if (held) {
        Object.assign(node, threadSize(held.thread, shownLevel));
        paintThread(box, held.thread, held.temporary, shownLevel, plan);
      }
    }
  }

  function redraw(): void {
    const lit = litNodes(plan, selected);
    for (const layer of [links, grips]) while (layer.firstChild) layer.removeChild(layer.firstChild);
    for (const node of nodes) {
      const box = boxes.get(node.id);
      if (!box) continue;
      frame(box, node);
      box.classList.toggle('st-dim', !!lit && !lit.has(node.id));
      box.classList.toggle('st-chosen', node.id === selected);
      if (node.kind === 'seat' || node.kind === 'thread') box.setAttribute('aria-pressed', String(node.id === selected));
    }
    drawLines(plan, nodes, links, grips, selected, lit);
  }

  let drafted: Element[] = [];
  function draft(from: string, to: Point | null, label: string): void {
    for (const element of drafted) element.remove();
    drafted = [];
    const node = nodes.find((candidate) => candidate.id === from);
    if (!to || !node) return;
    const { port, path } = draftLine(node, to);
    const line = shape('path', { class: 'st-stroke st-dashed st-drawn', d: path });
    const pill = h('div', { class: 'st-draft', text: label }) as HTMLElement;
    pill.style.setProperty('left', `${(port.x + to.x) / 2}px`);
    pill.style.setProperty('top', `${(port.y + to.y) / 2}px`);
    links.appendChild(line);
    world.appendChild(pill);
    drafted = [line, pill];
  }

  paint();
  redraw();
  return {
    nodes,
    world,
    seat: (key) => seats.get(key),
    thread: (key) => threads.get(key),
    box: (id) => boxes.get(id),
    setCamera: (camera) => world.style.setProperty('transform', `translate(${camera.x}px, ${camera.y}px) scale(${camera.scale})`),
    setLevel: (next) => {
      if (next === shownLevel) return;
      shownLevel = next;
      paint();
      redraw();
    },
    setLoads: (next) => {
      if (!next?.size && !seatLoads?.size) return;
      seatLoads = next?.size ? next : null;
      for (const node of nodes) {
        if (node.kind !== 'seat') continue;
        const box = boxes.get(node.id);
        const seat = seats.get(node.key);
        if (box && seat) paintSeat(box, seat, shownLevel, view.holders, seatLoads?.get(seat.key) || null);
      }
    },
    select: (id) => {
      selected = id;
      redraw();
    },
    redraw,
    draft,
  };
}
