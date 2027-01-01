import { appendAll, clear, h } from '../core/core-dom.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { editSeat } from './structure-edit-pure.ts';
import { emptySheet } from './structure-empty.ts';
import { wireGestures } from './structure-gestures.ts';
import type { Plan, StructureView } from './structure-model-pure.ts';
import { nodeAt } from './structure-lines-pure.ts';
import { paintPanel, paintThreadPanel } from './structure-panel.ts';
import { sheetLayout, spotBetween } from './structure-placement-pure.ts';
import type { SheetLayout } from './structure-placement-pure.ts';
import { addSeat, addThread, join, partyOf, removableSeat, removeSeat, removeThread, sameParty } from './structure-plan-pure.ts';
import type { Party } from './structure-plan-pure.ts';
import { createSheet } from './structure-sheet.ts';
import type { Sheet } from './structure-sheet.ts';
import { paintSeatForm } from './structure-seat-form.ts';
import { source } from './structure-source.ts';
import { editThread } from './structure-thread-edit-pure.ts';
import { paintThreadForm } from './structure-thread-form.ts';
import { toolbar } from './structure-toolbar.ts';
import type { Toolbar } from './structure-toolbar.ts';
import { openingCamera, overview, reveal } from './structure-view-pure.ts';
import { fitCamera, zoomLevel, zoomPercent, zoomStep } from './structure-zoom-pure.ts';
import type { Box, Camera, Point, Size } from './structure-zoom-pure.ts';

const PHONE = '(max-width: 760px)';
const OVERVIEW: Size = { width: 156, height: 96 };

interface Screen {
  sheet: Sheet;
  stage: HTMLElement;
  panel: HTMLElement;
  percent: HTMLElement;
  mini: HTMLElement;
  camera: Camera;
  signature: string;
  view: StructureView;
  opened: boolean;
  selected: string | null;
  linking: string[] | null;
  tools: Toolbar | null;
}

let screen: Screen | null = null;

const phone = (): boolean => matchMedia(PHONE).matches;
const viewSize = (stage: HTMLElement): Size => ({ width: stage.clientWidth, height: stage.clientHeight });

function place(box: HTMLElement, frame: Box): void {
  box.style.setProperty('left', `${frame.x - frame.width / 2}px`);
  box.style.setProperty('top', `${frame.y - frame.height / 2}px`);
  box.style.setProperty('width', `${frame.width}px`);
  box.style.setProperty('height', `${frame.height}px`);
}

function paintOverview(shown: Screen): void {
  const small = overview(shown.sheet.nodes, shown.camera, viewSize(shown.stage), OVERVIEW);
  clear(shown.mini);
  appendAll(shown.mini, small.boxes.map((frame, index) => {
    const dot = h('i', { class: shown.sheet.nodes[index]?.id === shown.selected ? 'me' : '' });
    place(dot, frame);
    return dot;
  }));
  const seen = h('b');
  place(seen, small.window);
  shown.mini.appendChild(seen);
}

function setCamera(shown: Screen, camera: Camera): void {
  shown.camera = camera;
  shown.sheet.setLevel(zoomLevel(camera.scale, shown.sheet.world.dataset.level as ReturnType<typeof zoomLevel>));
  shown.sheet.setCamera(camera);
  shown.percent.textContent = `${zoomPercent(camera)} %`;
  paintOverview(shown);
}

function choose(shown: Screen, id: string | null): void {
  shown.selected = id && (id.startsWith('seat:') || id.startsWith('thread:')) ? id : null;
  shown.sheet.select(shown.selected);
  const seat = shown.selected?.startsWith('seat:') ? shown.sheet.seat(shown.selected.slice(5)) : undefined;
  const held = shown.selected?.startsWith('thread:') ? shown.sheet.thread(shown.selected.slice(7)) : undefined;
  shown.panel.hidden = !seat && !held;
  paintChosen(shown);
  const node = shown.sheet.nodes.find((candidate) => candidate.id === shown.selected);
  if ((seat || held) && node) {
    const covered = phone() ? { right: 0, bottom: shown.panel.offsetHeight } : { right: shown.panel.offsetWidth, bottom: 0 };
    setCamera(shown, reveal(shown.camera, node, viewSize(shown.stage), covered));
  } else paintOverview(shown);
}

function editable(view: StructureView): boolean {
  return view.status === 'draft' && !phone();
}

function paintSeatPanel(shown: Screen, key: string): void {
  const seat = shown.sheet.seat(key);
  if (!seat) return;
  const close = (): void => choose(shown, null);
  const { plan } = shown.view.structure;
  if (!editable(shown.view)) return paintPanel(shown.panel, seat, shown.view.holders, close);
  paintSeatForm(shown.panel, seat, (change) => {
    const typed = change.field === 'brief' || change.field === 'name' || change.field === 'answer_within'
      || change.field === 'reinforce_at' || change.field === 'sessions_under';
    apply(shown, editSeat(shown.view.structure.plan, key, change), !typed);
  }, removableSeat(plan, key) ? () => remove(shown, removeSeat(shown.view.structure.plan, key, tp('structures.new_thread'))) : null, close);
}

function paintThread(shown: Screen, key: string): void {
  const held = shown.sheet.thread(key);
  if (!held) return;
  const close = (): void => choose(shown, null);
  const { plan } = shown.view.structure;
  if (!editable(shown.view)) return paintThreadPanel(shown.panel, held.thread, !!held.temporary, plan, close);
  paintThreadForm(shown.panel, held.thread, !!held.temporary, plan, (change) => {
    apply(shown, editThread(shown.view.structure.plan, key, change), change.field !== 'name' && change.field !== 'goal');
  }, () => remove(shown, removeThread(shown.view.structure.plan, key)), close);
}

function paintChosen(shown: Screen): void {
  const [kind, key] = (shown.selected || '').split(':');
  if (kind === 'seat' && key) paintSeatPanel(shown, key);
  if (kind === 'thread' && key) paintThread(shown, key);
}

const signatureOf = (view: StructureView): string =>
  JSON.stringify([view.structure.name, view.structure.plan, view.status, view.holders, document.documentElement.lang]);

function redrawSheet(shown: Screen, plan: Plan, layout: SheetLayout): void {
  shown.view = { ...shown.view, structure: { ...shown.view.structure, plan, layout } };
  const sheet = createSheet(shown.view, shown.sheet.world.dataset.level as ReturnType<typeof zoomLevel>);
  clear(shown.stage).appendChild(sheet.world);
  shown.sheet = sheet;
  shown.signature = signatureOf(shown.view);
  sheet.select(shown.selected);
  setCamera(shown, shown.camera);
  void source.savePlan(plan);
}

function apply(shown: Screen, plan: Plan, repaint: boolean): void {
  redrawSheet(shown, plan, sheetLayout(shown.sheet.nodes));
  if (!repaint) return;
  const focused = (document.activeElement as HTMLElement | null)?.dataset?.field;
  paintChosen(shown);
  if (focused) shown.panel.querySelector<HTMLElement>(`[data-field="${focused}"]`)?.focus();
}

function remove(shown: Screen, plan: Plan): void {
  const layout = sheetLayout(shown.sheet.nodes);
  choose(shown, null);
  redrawSheet(shown, plan, layout);
}

function newSeat(shown: Screen, at: Point | null): void {
  const spot = at && toWorld(shown.camera, at);
  const under = spot ? nodeAt(shown.sheet.nodes, spot)?.id : shown.selected;
  const added = addSeat(shown.view.structure.plan, { seat: tp('structures.new_seat'), thread: tp('structures.new_thread') },
    under?.startsWith('seat:') ? under.slice(5) : undefined);
  const layout = sheetLayout(shown.sheet.nodes);
  if (spot && !nodeAt(shown.sheet.nodes, spot)) layout.seats[added.key] = spot;
  redrawSheet(shown, added.plan, layout);
  void source.saveLayout(sheetLayout(shown.sheet.nodes));
  choose(shown, `seat:${added.key}`);
}

function setLinking(shown: Screen, picked: string[] | null): void {
  for (const id of shown.linking || []) shown.sheet.box(id)?.classList.remove('st-picked');
  for (const id of picked || []) shown.sheet.box(id)?.classList.add('st-picked');
  shown.linking = picked;
  shown.tools?.setLinking(picked ? picked.length : null);
}

function link(shown: Screen, id: string): void {
  const [first] = shown.linking || [];
  if (!first) return setLinking(shown, [id]);
  const thread = [first, id].find((node) => node.startsWith('thread:'));
  const parties = [first, id].map(partyOf).filter((party): party is Party => !!party);
  const { plan } = shown.view.structure;
  const [one, other] = parties;
  const layout = sheetLayout(shown.sheet.nodes);
  let chosen = '';
  let next = plan;
  if (thread && one) {
    chosen = thread;
    next = join(plan, thread.slice(7), one);
  } else if (one && other && !sameParty(one, other)) {
    const added = addThread(plan, tp('structures.new_thread'), parties);
    chosen = `thread:${added.key}`;
    next = added.plan;
    const [from, to] = [first, id].map((node) => shown.sheet.nodes.find((candidate) => candidate.id === node));
    if (from && to) layout.threads[added.key] = spotBetween(from, to, shown.sheet.nodes);
  } else return;
  setLinking(shown, null);
  redrawSheet(shown, next, layout);
  choose(shown, chosen);
}

const toWorld = (camera: Camera, at: Point): Point => ({ x: (at.x - camera.x) / camera.scale, y: (at.y - camera.y) / camera.scale });

function linkDropped(shown: Screen, from: string, at: Point): void {
  const target = nodeAt(shown.sheet.nodes, toWorld(shown.camera, at));
  if (!target || target.id === from) return;
  shown.linking = [from];
  link(shown, target.id);
  setLinking(shown, null);
}

async function start(): Promise<void> {
  const added = addSeat({ seats: [] }, { seat: tp('structures.new_seat'), thread: tp('structures.new_thread') });
  await source.create({ status: 'draft', structure: { name: tp('structures.new_name'), purpose: '', plan: added.plan } });
  await loadStructures();
}

function build(el: HTMLElement, view: StructureView, signature: string): Screen {
  const sheet = createSheet(view, 'mid');
  const stage = h('div', { class: 'st-stage' }, sheet.world) as HTMLElement;
  const panel = h('aside', { class: 'st-panel', hidden: true }) as HTMLElement;
  const percent = h('span', { class: 'st-percent', 'aria-live': 'polite' }) as HTMLElement;
  const mini = h('div', { class: 'st-mini', 'aria-hidden': 'true' }) as HTMLElement;
  const shown: Screen = { sheet, stage, panel, percent, mini, camera: { scale: 1, x: 0, y: 0 }, signature, view, opened: false, selected: null, linking: null, tools: null };
  if (editable(view)) {
    shown.tools = toolbar(stage, (at) => newSeat(shown, at), () => setLinking(shown, shown.linking ? null : []));
  }
  const middle = () => ({ x: stage.clientWidth / 2, y: stage.clientHeight / 2 });
  const button = (text: string, label: string, onclick: () => void): HTMLElement =>
    h('button', { type: 'button', text, title: label, 'aria-label': label, onclick });
  appendAll(clear(el), [
    stage,
    h('div', { class: 'st-title' }, h('h1', { text: view.structure.name }),
      h('span', { class: 'st-status', text: tp(`structures.status_${view.status}`) }),
      shown.tools?.bar),
    h('div', { class: 'st-zoom' },
      button('−', tp('structures.zoom_out'), () => setCamera(shown, zoomStep(shown.camera, middle(), -1))),
      percent,
      button('+', tp('structures.zoom_in'), () => setCamera(shown, zoomStep(shown.camera, middle(), 1))),
      button(tp('structures.see_all'), tp('structures.see_all'), () => setCamera(shown, fitCamera(shown.sheet.nodes, viewSize(stage))))),
    mini,
    panel,
  ]);
  panel.addEventListener('keydown', (event: KeyboardEvent) => {
    if (event.key === 'Escape') choose(shown, null);
  });
  wireGestures(stage, {
    camera: () => shown.camera,
    setCamera: (camera) => setCamera(shown, camera),
    node: (id) => shown.sheet.nodes.find((node) => node.id === id),
    movable: () => !phone(),
    drawNodes: () => { shown.sheet.redraw(); paintOverview(shown); },
    dropped: () => void source.saveLayout(sheetLayout(shown.sheet.nodes)),
    pressed: (id) => (shown.linking && id ? link(shown, id) : choose(shown, id)),
    draws: (_, fromPort) => editable(shown.view) && (fromPort || !!shown.linking),
    draft: (from, at) => shown.sheet.draft(from, at && toWorld(shown.camera, at), tp('structures.new_thread')),
    linked: (from, at) => linkDropped(shown, from, at),
  });
  el.onkeydown = (event: KeyboardEvent) => {
    if (event.key === 'Escape' && shown.linking) setLinking(shown, null);
  };
  return shown;
}

export async function loadStructures(): Promise<void> {
  const el = document.querySelector<HTMLElement>('#view-structures');
  if (!el) return;
  const view = await source.load();
  if (!view) {
    screen = null;
    appendAll(clear(el), [emptySheet(phone() ? null : () => void start())]);
    return;
  }
  const signature = signatureOf(view);
  if (!screen || screen.signature !== signature || !el.contains(screen.stage)) {
    screen = build(el, view, signature);
  }
  if (!screen.opened && screen.stage.clientWidth) {
    screen.opened = true;
    setCamera(screen, openingCamera(screen.sheet.nodes, viewSize(screen.stage), phone()));
  }
}

addEventListener('odea:lang', () => {
  if (screen) void loadStructures();
});
