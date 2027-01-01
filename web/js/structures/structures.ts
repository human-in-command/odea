import { appendAll, clear, h } from '../core/core-dom.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { editSeat } from './structure-edit-pure.ts';
import type { SeatChange } from './structure-edit-pure.ts';
import { emptySheet } from './structure-empty.ts';
import { wireGestures } from './structure-gestures.ts';
import type { StructureView } from './structure-model-pure.ts';
import { paintPanel, paintThreadPanel } from './structure-panel.ts';
import { sheetLayout } from './structure-placement-pure.ts';
import { createSheet } from './structure-sheet.ts';
import type { Sheet } from './structure-sheet.ts';
import { paintSeatForm } from './structure-seat-form.ts';
import { source } from './structure-source.ts';
import { openingCamera, overview, reveal } from './structure-view-pure.ts';
import { fitCamera, zoomLevel, zoomPercent, zoomStep } from './structure-zoom-pure.ts';
import type { Box, Camera, Size } from './structure-zoom-pure.ts';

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
  const close = (): void => choose(shown, null);
  shown.panel.hidden = !seat && !held;
  if (seat) paintSeatPanel(shown, seat.key);
  if (held) paintThreadPanel(shown.panel, held.thread, !!held.temporary, shown.view.structure.plan, close);
  const node = shown.sheet.nodes.find((candidate) => candidate.id === shown.selected);
  if ((seat || held) && node) {
    const covered = phone() ? { right: 0, bottom: shown.panel.offsetHeight } : { right: shown.panel.offsetWidth, bottom: 0 };
    setCamera(shown, reveal(shown.camera, node, viewSize(shown.stage), covered));
  } else paintOverview(shown);
}

function paintSeatPanel(shown: Screen, key: string): void {
  const seat = shown.sheet.seat(key);
  if (!seat) return;
  const close = (): void => choose(shown, null);
  if (shown.view.status === 'draft' && !phone()) paintSeatForm(shown.panel, seat, (change) => edit(shown, key, change), close);
  else paintPanel(shown.panel, seat, shown.view.holders, close);
}

const signatureOf = (view: StructureView): string =>
  JSON.stringify([view.structure.name, view.structure.plan, view.status, view.holders, document.documentElement.lang]);

function edit(shown: Screen, key: string, change: SeatChange): void {
  const plan = editSeat(shown.view.structure.plan, key, change);
  shown.view = { ...shown.view, structure: { ...shown.view.structure, plan, layout: sheetLayout(shown.sheet.nodes) } };
  const sheet = createSheet(shown.view, shown.sheet.world.dataset.level as ReturnType<typeof zoomLevel>);
  clear(shown.stage).appendChild(sheet.world);
  shown.sheet = sheet;
  shown.signature = signatureOf(shown.view);
  sheet.select(shown.selected);
  setCamera(shown, shown.camera);
  void source.savePlan(plan);
  if (change.field === 'brief' || change.field === 'answer_within' || change.field === 'reinforce_at' || change.field === 'sessions_under') return;
  const focused = (document.activeElement as HTMLElement | null)?.dataset?.field;
  paintSeatPanel(shown, key);
  if (focused) shown.panel.querySelector<HTMLElement>(`[data-field="${focused}"]`)?.focus();
}

function build(el: HTMLElement, view: StructureView, signature: string): Screen {
  const sheet = createSheet(view, 'mid');
  const stage = h('div', { class: 'st-stage' }, sheet.world) as HTMLElement;
  const panel = h('aside', { class: 'st-panel', hidden: true }) as HTMLElement;
  const percent = h('span', { class: 'st-percent', 'aria-live': 'polite' }) as HTMLElement;
  const mini = h('div', { class: 'st-mini', 'aria-hidden': 'true' }) as HTMLElement;
  const shown: Screen = { sheet, stage, panel, percent, mini, camera: { scale: 1, x: 0, y: 0 }, signature, view, opened: false, selected: null };
  const middle = () => ({ x: stage.clientWidth / 2, y: stage.clientHeight / 2 });
  const button = (text: string, label: string, onclick: () => void): HTMLElement =>
    h('button', { type: 'button', text, title: label, 'aria-label': label, onclick });
  appendAll(clear(el), [
    stage,
    h('div', { class: 'st-title' }, h('h1', { text: view.structure.name }),
      h('span', { class: 'st-status', text: tp(`structures.status_${view.status}`) })),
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
    pressed: (id) => choose(shown, id),
  });
  return shown;
}

export async function loadStructures(): Promise<void> {
  const el = document.querySelector<HTMLElement>('#view-structures');
  if (!el) return;
  const view = await source.load();
  if (!view) {
    screen = null;
    appendAll(clear(el), [emptySheet()]);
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
