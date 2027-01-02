import { navigate } from '../core/core.ts';
import { appendAll, clear, h } from '../core/core-dom.ts';
import { archiveHost, paintAbout, type About } from './structure-about.ts';
import { archivedSection, paintStructures } from './structure-catalog.ts';
import { aimShelf, shelfOf, unfoldAimed, type ShelfHost } from './structure-shelf.ts';
import { archivedLines, chooseStructure, structureLines } from './structure-catalog-pure.ts';
import { acts, flawNode, flawOf, type Acts } from './structure-acts.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { editSeat } from './structure-edit-pure.ts';
import { emptySheet } from './structure-empty.ts';
import { wireGestures } from './structure-gestures.ts';
import type { Plan } from './structure-model-pure.ts';
import { nodeAt } from './structure-lines-pure.ts';
import { paintPanel, paintThreadPanel } from './structure-panel.ts';
import { paintLinkable } from './structure-link.ts';
import { crewExtraActions } from './structure-crew-actions.ts';
import { crewControls, paintCrews, paintVersions } from './structure-lists.ts';
import { paintAttention, paintAttentionButton } from './structure-attention.ts';
import { type AttentionLine, markedBlocks } from './structure-attention-pure.ts';
import { createFigures, type FiguresPanel } from './structure-figures.ts';
import { createFillStore, crewInstaller, runFillCrew, type FillStore } from './structure-fill.ts';
import { crewRemovalActions } from './structure-removal.ts';
import { paintMini } from './structure-overview.ts';
import { chosenCrew, isWaitingRemoval, type VersionEntry } from './structure-lists-pure.ts';
import { sheetLayout, spotBetween, type SheetLayout } from './structure-placement-pure.ts';
import { addSeat, addThread, allThreads, freeKey, join, partyOf, removableSeat, removeSeat, removeThread, sameParty, type Party } from './structure-plan-pure.ts';
import { createSheet, type Sheet } from './structure-sheet.ts';
import { paintSeatForm } from './structure-seat-form.ts';
import { seatOfCrew } from './structure-seat-actions.ts';
import { source, type Flaw, type Loaded, type Pinnable } from './structure-source.ts';
import { problemText } from './structure-problem-pure.ts';
import { editThread } from './structure-thread-edit-pure.ts';
import { paintThreadForm } from './structure-thread-form.ts';
import { toolbar, type Toolbar } from './structure-toolbar.ts';
import { openingCamera, reveal } from './structure-view-pure.ts';
import { clearPanel, fitCamera, zoomLevel, zoomPercent, zoomStep, type Camera, type Point, type Size } from './structure-zoom-pure.ts';

const PHONE = '(max-width: 760px)';

type List = 'structures' | 'versions' | 'crews' | 'figures' | 'attention' | 'about';

interface Screen {
  sheet: Sheet;
  stage: HTMLElement;
  panel: HTMLElement;
  percent: HTMLElement;
  mini: HTMLElement;
  status: HTMLElement;
  pausedChip: HTMLElement;
  camera: Camera;
  signature: string;
  view: Loaded;
  acts: Acts;
  dirty: boolean;
  refusal: Flaw | null;
  opened: boolean;
  selected: string | null;
  linking: string[] | null;
  tools: Toolbar | null;
  list: List | null;
  lists: Record<Exclude<List, 'about'>, HTMLElement>;
  heading: HTMLElement;
  lang: string;
  sending: boolean;
  pressing: boolean;
  versions: VersionEntry[] | null;
  versionsFailed: boolean;
  figures: FiguresPanel;
  fills: FillStore;
  repositories: Record<number, string>;
  title: HTMLElement;
}

let screen: Screen | null = null;
let crewShown: number | null = null;
let library: Pinnable[] | null = null;

const phone = (): boolean => matchMedia(PHONE).matches;
const viewSize = (stage: HTMLElement): Size => ({ width: stage.clientWidth, height: stage.clientHeight });

const paintOverview = (shown: Screen): void => paintMini(shown.mini, shown.sheet.nodes, shown.camera, viewSize(shown.stage), shown.selected);

function setCamera(shown: Screen, camera: Camera): void {
  shown.camera = camera;
  shown.sheet.setLevel(zoomLevel(camera.scale, shown.sheet.world.dataset.level as ReturnType<typeof zoomLevel>));
  shown.sheet.setCamera(camera);
  shown.percent.textContent = `${zoomPercent(camera)} %`;
  paintOverview(shown);
}

function withCrew(view: Loaded): Loaded {
  const holders = chosenCrew(view.crews, crewShown)?.holders;
  return holders ? { ...view, holders } : view;
}

function describe(shown: Screen, about: About): void {
  shown.dirty = true;
  shown.refusal = null;
  shown.view = { ...shown.view, structure: { ...shown.view.structure, ...about } };
  paintActs(shown);
}

function paintList(shown: Screen): void {
  for (const [name, button] of Object.entries(shown.lists)) button.setAttribute('aria-pressed', String(shown.list === name));
  if (!shown.list) return;
  const close = (): void => openList(shown, null);
  const { crews, version } = shown.view;
  if (shown.list === 'about') {
    const { name, purpose, plan } = shown.view.structure;
    const arch = editable() ? archiveHost(shown.view.id, crews, shown.dirty, () => { screen = null; return loadStructures(); }, loadStructures) : null;
    const onPlan = editable() ? (nextPlan: Plan) => change(shown, nextPlan, sheetLayout(shown.sheet.nodes)) : undefined;
    return paintAbout(shown.panel, { name, purpose }, editable(), (next) => describe(shown, next), close, arch, plan, onPlan);
  }
  if (shown.list === 'structures') return paintStructures(shown.panel, structureLines(), shown.view.id, shown.dirty, (id) => void openStructure(id), close, shelfOf(shelfHost, () => paintList(shown)));
  if (shown.list === 'figures') return shown.figures.paint(shown.panel, shown.view, close);
  const fill = (bucket: 'crews' | 'attention') => (crew: number): Promise<void> =>
    runFillCrew(crew, shown.fills[bucket], loadStructures).finally(() => { if (screen === shown && shown.list === bucket) paintList(shown); });
  if (shown.list === 'attention') return paintAttention(shown.panel, shown.view, editable(), close, () => paintList(shown), (line) => void settle(shown, line), loadStructures, shown.fills.attention, fill('attention'));
  if (shown.list === 'versions') return paintVersions(shown.panel, shown.versions, crews, version, shown.versionsFailed, close);
  const repaintCrews = (): void => { if (screen === shown && shown.list === 'crews') paintList(shown); };
  const install = editable() && !shown.view.archived_at ? crewInstaller(shown.view, shown.fills.crews, (id) => { crewShown = id; }, loadStructures, repaintCrews) : null;
  const remove = editable() ? crewRemovalActions(loadStructures, repaintCrews) : null;
  const controls = editable() ? crewControls((next) => {
    if (screen === shown) { refresh(shown, withCrew(next)); paintActs(shown); repaintCrews(); }
  }) : null;
  const extra = editable() ? crewExtraActions(async (loaded) => {
    crewShown = chosenCrew(loaded.crews, crewShown)?.id ?? crewShown; chooseStructure(loaded.id);
    await loadStructures(); repaintCrews();
  }) : null;
  paintCrews(shown.panel, crews, chosenCrew(crews, crewShown)?.id, shown.repositories, (id) => { pickCrew(shown, id); paintList(shown); },
    close, shown.view.structure.plan, shown.dirty ? null : version, editable() ? applyWaiting : null, fill('crews'), shown.fills.crews, install, remove, controls,
    shown.view.id, shown.view.documents, extra);
}

function pickCrew(shown: Screen, id: number): void {
  crewShown = id;
  shown.view = withCrew(shown.view);
  redrawSheet(shown, shown.view.structure.plan, sheetLayout(shown.sheet.nodes));
}

async function settle(shown: Screen, { structure, act }: AttentionLine): Promise<void> {
  if (!act || 'lift_pause' in act.target || 'fill_crew' in act.target) return;
  if ('thread' in act.target) return navigate(`/threads/${act.target.thread}`);
  if (structure !== shown.view.id) await openStructure(structure);
  if (screen?.view.id !== structure) return;
  pickCrew(screen, act.target.crew);
  choose(screen, `seat:${act.target.seat}`);
}

const shelfHost: ShelfHost = { editable: () => editable(), reload: () => loadStructures(), opened: () => { crewShown = null; } };

async function openStructure(id: number): Promise<void> {
  if (screen?.dirty || screen?.view.id === id) return;
  chooseStructure(id);
  crewShown = null;
  await loadStructures();
  if (screen) openList(screen, 'structures');
}

export function aimStructure(id: number, crew: number): void {
  if (screen?.dirty) return;
  chooseStructure(id);
  aimShelf(id);
  crewShown = crew;
}

async function loadList(shown: Screen, name: List): Promise<void> {
  if (name === 'figures') return void shown.figures.load(shown.view);
  if (name !== 'versions' && name !== 'crews') return;
  try {
    if (name === 'versions') shown.versions = await source.versions(shown.view);
    else shown.repositories = await source.repositories();
  } catch {
    if (name === 'versions') shown.versionsFailed = true;
  }
  if (shown.list === name && !shown.panel.contains(document.activeElement)) paintList(shown);
}

function openList(shown: Screen, name: List | null): void {
  if (name) choose(shown, null);
  shown.list = name;
  shown.panel.hidden = !name;
  shown.versionsFailed = false;
  paintList(shown);
  shown.figures.sync(shown.sheet, shown.view, name === 'figures');
  makeRoom(shown);
  if (name && !phone() && shown.opened && shown.panel.offsetWidth > 0) {
    setCamera(shown, clearPanel(shown.camera, shown.sheet.nodes, viewSize(shown.stage), 40, cameraInsets(shown)));
  }
  if (name) void loadList(shown, name);
}

function choose(shown: Screen, id: string | null): void {
  if (id?.startsWith('about:')) {
    openList(shown, 'about');
    shown.panel.querySelector<HTMLElement>(`[data-field="${id}"]`)?.focus();
    return;
  }
  shown.list = null;
  shown.figures.sync(shown.sheet, shown.view, false);
  for (const button of Object.values(shown.lists)) button.setAttribute('aria-pressed', 'false');
  shown.selected = id && (id.startsWith('seat:') || id.startsWith('thread:')) ? id : null;
  shown.sheet.select(shown.selected);
  const seat = shown.selected?.startsWith('seat:') ? shown.sheet.seat(shown.selected.slice(5)) : undefined;
  const held = shown.selected?.startsWith('thread:') ? shown.sheet.thread(shown.selected.slice(7)) : undefined;
  shown.panel.hidden = !seat && !held;
  paintChosen(shown);
  makeRoom(shown);
  const node = shown.sheet.nodes.find((candidate) => candidate.id === shown.selected);
  if ((seat || held) && node) {
    const covered = phone() ? { right: 0, bottom: shown.panel.offsetHeight } : { right: shown.panel.offsetWidth, bottom: 0 };
    setCamera(shown, reveal(shown.camera, node, viewSize(shown.stage), covered));
  } else paintOverview(shown);
}

const editable = (): boolean => !phone();

function makeRoom(shown: Screen): void {
  const { notice } = shown.acts;
  const frame = shown.stage.parentElement;
  const covered = phone() && !shown.panel.hidden;
  const room = !frame || covered || notice.hidden || !notice.offsetHeight ? 0 : frame.clientHeight - notice.offsetTop + 8;
  shown.stage.style.setProperty('bottom', `${room}px`);
}

const statusOf = (shown: Screen): string => {
  if (shown.dirty) return tp('structures.status_draft');
  if (shown.view.request) return tp(`structures.request_${shown.view.request.state}`);
  return tp(shown.view.state === 'draft' && !phone() ? 'structures.status_saved' : `structures.status_${shown.view.state}`);
};

function paintActs(shown: Screen): void {
  shown.acts.paint(shown.view, shown.dirty, shown.refusal, editable());
  if (shown.sending) for (const button of shown.acts.bar.querySelectorAll('button')) (button as HTMLButtonElement).disabled = true;
  shown.heading.textContent = shown.view.structure.name;
  shown.status.textContent = statusOf(shown);
  const activeCrew = chosenCrew(shown.view.crews, crewShown);
  shown.pausedChip.hidden = !activeCrew || !activeCrew.paused || isWaitingRemoval(activeCrew);
  const counts = { structures: structureLines().length, versions: shown.view.version, crews: shown.view.crews.length };
  for (const [name, label] of [['structures', 'catalog'], ['versions', 'versions'], ['crews', 'crews']] as const) {
    const text = tp(`structures.${label}`);
    shown.lists[name].textContent = phone() ? text : `${text} · ${counts[name]}`;
  }
  shown.lists.figures.textContent = tp('structures.figures');
  paintAttentionButton(shown.lists.attention, shown.view);
  makeRoom(shown);
  const marked = markedBlocks(shown.view.attention || []);
  const flawed = flawNode(shown.refusal || (shown.dirty ? null : shown.view.missing));
  for (const node of shown.sheet.nodes) shown.sheet.box(node.id)?.classList.toggle('st-missing', node.id === flawed || marked.has(node.id));
}

function editedSince(shown: Screen, sent: Loaded): boolean {
  const { plan, name, purpose } = shown.view.structure;
  return plan !== sent.structure.plan || name !== sent.structure.name || purpose !== sent.structure.purpose;
}

async function send(shown: Screen, request: (view: Loaded) => Promise<Loaded>, places: boolean): Promise<void> {
  if (shown.sending) return;
  const sent = shown.view;
  shown.sending = true;
  paintActs(shown);
  try {
    const answer = await request(sent);
    const edited = editedSince(shown, sent);
    const { name, purpose, plan, layout } = shown.view.structure;
    shown.view = withCrew(edited ? { ...answer, documents: { ...shown.view.documents, ...answer.documents }, structure: { ...answer.structure, name, purpose, plan, ...(layout ? { layout } : {}) } } : answer);
    shown.dirty = edited;
    shown.refusal = null;
    shown.versions = null;
    shown.sending = false;
    redrawSheet(shown, shown.view.structure.plan, sheetLayout(shown.sheet.nodes));
    if (shown.list) void loadList(shown, shown.list);
    if (places) await source.saveLayout(shown.view, sheetLayout(shown.sheet.nodes));
  } catch (error) {
    shown.sending = false;
    const flaw = flawOf(error);
    if (flaw.code === 'structure_unchanged') shown.dirty = editedSince(shown, sent);
    else shown.refusal = flaw;
    paintActs(shown);
  }
}

function change(shown: Screen, plan: Plan, layout: SheetLayout): void {
  shown.dirty = true;
  shown.refusal = null;
  redrawSheet(shown, plan, layout);
}

function paintSeatPanel(shown: Screen, key: string): void {
  const seat = shown.sheet.seat(key);
  if (!seat) return;
  const close = (): void => choose(shown, null);
  const { plan } = shown.view.structure;
  const crew = chosenCrew(shown.view.crews, crewShown);
  const inCrew = crew ? seatOfCrew(shown.view, shown.dirty, crew, seat, () => seatFilled(key), editable()) : null;
  if (!editable()) return paintPanel(shown.panel, seat, shown.view.holders, plan, close, inCrew);
  paintSeatForm(shown.panel, seat, (change) => {
    const typed = change.field === 'brief' || change.field === 'name' || change.field === 'answer_within'
      || change.field === 'reinforce_at' || change.field === 'sessions_under';
    apply(shown, editSeat(shown.view.structure.plan, key, change), !typed);
  }, removableSeat(plan, key) ? () => remove(shown, removeSeat(shown.view.structure.plan, key, tp('structures.new_thread'))) : null, close, plan, inCrew);
}

async function applyWaiting(crew: number): Promise<string> {
  try {
    await source.applyWaiting(crew);
  } catch (error) {
    return problemText(flawOf(error), screen?.view.structure.plan || { seats: [] } as unknown as Plan);
  }
  await loadStructures();
  if (screen?.list === 'crews') paintList(screen);
  return '';
}

async function seatFilled(key: string): Promise<void> {
  await loadStructures();
  if (screen?.dirty) redrawSheet(screen, screen.view.structure.plan, sheetLayout(screen.sheet.nodes));
  if (screen && screen.selected === `seat:${key}`) paintChosen(screen);
}

function paintThread(shown: Screen, key: string): void {
  const held = shown.sheet.thread(key);
  if (!held) return;
  const close = (): void => choose(shown, null);
  const { plan } = shown.view.structure;
  if (!editable()) return paintThreadPanel(shown.panel, held.thread, !!held.temporary, plan, close, shown.view.documents);
  const crew = chosenCrew(shown.view.crews, crewShown);
  paintLinkable(held.temporary || shown.dirty || crew?.version !== shown.view.version ? null
    : { panel: shown.panel, crew, key, name: held.thread.name, close, repaint: () => { if (screen === shown) paintChosen(shown); }, linked: () => loadStructures() },
  () => paintThreadForm(shown.panel, held.thread, !!held.temporary, plan, (change) => {
    apply(shown, editThread(shown.view.structure.plan, key, change), change.field !== 'name' && change.field !== 'goal');
  }, () => remove(shown, removeThread(shown.view.structure.plan, key)), close, shown.view.documents, library || [],
  (found) => pin(shown, key, found)));
  if (!library) void readLibrary(shown);
}

async function readLibrary(shown: Screen): Promise<void> {
  library = [];
  try {
    library = await source.library();
  } catch {
    library = null;
    return;
  }
  if (shown.selected?.startsWith('thread:') && !shown.panel.contains(document.activeElement)) paintChosen(shown);
}

function pin(shown: Screen, thread: string, found: Pinnable): void {
  const { documents, structure } = shown.view;
  const { plan } = structure;
  const known = Object.keys(documents).find((key) => documents[key]?.id === found.id);
  const key = known || freeKey('document', [...Object.keys(documents), ...allThreads(plan).flatMap((held) => held.documents || [])]);
  shown.view = { ...shown.view, documents: { ...documents, [key]: found } };
  apply(shown, editThread(plan, thread, { field: 'pin', document: key }), true);
}

function paintChosen(shown: Screen): void {
  const [kind, key] = (shown.selected || '').split(':');
  if (kind === 'seat' && key) paintSeatPanel(shown, key);
  if (kind === 'thread' && key) paintThread(shown, key);
}

const signatureOf = (view: Loaded): string =>
  JSON.stringify([view.id, view.version, view.state, view.structure.name, view.structure.plan, view.holders, view.crews, view.missing, view.request, view.attention, structureLines(), archivedLines(), document.documentElement.lang]);

function redrawSheet(shown: Screen, plan: Plan, layout: SheetLayout): void {
  shown.view = { ...shown.view, structure: { ...shown.view.structure, plan, layout } };
  const sheet = createSheet(shown.view, shown.sheet.world.dataset.level as ReturnType<typeof zoomLevel>);
  clear(shown.stage).appendChild(sheet.world);
  shown.sheet = sheet;
  shown.signature = signatureOf(shown.view);
  shown.figures.sync(sheet, shown.view, shown.list === 'figures');
  sheet.select(shown.selected);
  setCamera(shown, shown.camera);
  paintActs(shown);
}

function apply(shown: Screen, plan: Plan, repaint: boolean): void {
  change(shown, plan, sheetLayout(shown.sheet.nodes));
  if (!repaint) return;
  const focused = (document.activeElement as HTMLElement | null)?.dataset?.field;
  paintChosen(shown);
  if (focused) shown.panel.querySelector<HTMLElement>(`[data-field="${focused}"]`)?.focus();
}

function remove(shown: Screen, plan: Plan): void {
  const layout = sheetLayout(shown.sheet.nodes);
  choose(shown, null);
  change(shown, plan, layout);
}

function newSeat(shown: Screen, at: Point | null): void {
  const spot = at && toWorld(shown.camera, at);
  const under = spot ? nodeAt(shown.sheet.nodes, spot)?.id : shown.selected;
  const added = addSeat(shown.view.structure.plan, { seat: tp('structures.new_seat'), thread: tp('structures.new_thread') },
    under?.startsWith('seat:') ? under.slice(5) : undefined);
  const layout = sheetLayout(shown.sheet.nodes);
  if (spot && !nodeAt(shown.sheet.nodes, spot)) layout.seats[added.key] = spot;
  change(shown, added.plan, layout);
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
  change(shown, next, layout);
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

async function start(el: HTMLElement): Promise<void> {
  const added = addSeat({ seats: [] }, { seat: tp('structures.new_seat'), thread: tp('structures.new_thread') });
  const made = await source.create({ name: tp('structures.new_name'), purpose: '', plan: added.plan });
  show(el, made);
}

function build(el: HTMLElement, view: Loaded, signature: string): Screen {
  const sheet = createSheet(view, 'mid');
  const stage = h('div', { class: 'st-stage' }, sheet.world) as HTMLElement;
  const panel = h('aside', { class: 'st-panel', hidden: true }) as HTMLElement;
  const percent = h('span', { class: 'st-percent', 'aria-live': 'polite' }) as HTMLElement;
  const mini = h('div', { class: 'st-mini', 'aria-hidden': 'true' }) as HTMLElement;
  const status = h('span', { class: 'st-status' }) as HTMLElement;
  const pausedChip = h('button', { type: 'button', class: 'st-chip-state st-paused', hidden: true, dataset: { act: 'paused-chip' },
    text: tp('structures.paused_badge'), onclick: () => openList(shown, 'crews') }) as HTMLElement;
  const titleBar = h('div', { class: 'st-title' }) as HTMLElement;
  const listButton = (name: Exclude<List, 'about'>): HTMLElement => h('button', {
    type: 'button', class: 'btn small st-list-button', dataset: { list: name }, 'aria-pressed': 'false',
    onclick: () => openList(shown, shown.list === name ? null : name),
  }) as HTMLElement;
  const heading = h('span', {}) as HTMLElement;
  const named = h('h1', {}, h('button', { type: 'button', class: 'st-name-button', dataset: { list: 'about' },
    title: tp('structures.about_open'), 'aria-label': tp('structures.about_open'), onclick: () => openList(shown, shown.list === 'about' ? null : 'about') },
  heading, h('span', { class: 'st-pencil', 'aria-hidden': 'true', text: '✎' }))) as HTMLElement;
  const lists = { structures: listButton('structures'), versions: listButton('versions'), crews: listButton('crews'), figures: listButton('figures'), attention: listButton('attention') };
  const figures = createFigures(() => {
    if (screen !== shown) return;
    if (shown.list === 'figures') paintList(shown);
    shown.figures.sync(shown.sheet, shown.view, shown.list === 'figures');
  });
  const shown: Screen = { sheet, stage, panel, percent, mini, status, pausedChip, lists, heading, lang: document.documentElement.lang, sending: false, pressing: false, list: null, versions: null, versionsFailed: false, figures, fills: createFillStore(), repositories: {}, title: titleBar, camera: { scale: 1, x: 0, y: 0 }, signature, view, opened: false, selected: null, linking: null, tools: null, dirty: false, refusal: null, acts: acts({
    save: () => void send(shown, source.save, true),
    validate: () => void send(shown, source.validate, false),
    reload: () => { shown.dirty = false; screen = null; void loadStructures(); },
    show: (node) => choose(shown, node),
  }) };
  if (editable()) shown.tools = toolbar(stage, (at) => newSeat(shown, at), () => setLinking(shown, shown.linking ? null : []));
  appendAll(titleBar, [named, status, pausedChip, shown.tools?.bar,
    h('div', { class: 'st-lists' }, lists.structures, lists.versions, lists.crews, lists.figures, lists.attention)]);
  const middle = () => ({ x: stage.clientWidth / 2, y: stage.clientHeight / 2 });
  const button = (text: string, label: string, onclick: () => void): HTMLElement =>
    h('button', { type: 'button', text, title: label, 'aria-label': label, onclick });
  appendAll(clear(el), [
    stage, titleBar,
    h('div', { class: 'st-zoom' },
      button('−', tp('structures.zoom_out'), () => setCamera(shown, zoomStep(shown.camera, middle(), -1))),
      percent,
      button('+', tp('structures.zoom_in'), () => setCamera(shown, zoomStep(shown.camera, middle(), 1))),
      button(tp('structures.see_all'), tp('structures.see_all'), () => setCamera(shown, fitCamera(shown.sheet.nodes, viewSize(stage), 40, cameraInsets(shown))))),
    shown.acts.bar, shown.acts.notice, mini, panel,
  ]);
  panel.addEventListener('keydown', (event: KeyboardEvent) => { if (event.key === 'Escape') choose(shown, null); });
  wireGestures(stage, {
    camera: () => shown.camera,
    setCamera: (camera) => setCamera(shown, camera),
    node: (id) => shown.sheet.nodes.find((node) => node.id === id),
    movable: () => !phone(),
    drawNodes: () => { shown.sheet.redraw(); paintOverview(shown); },
    dropped: () => {
      const layout = sheetLayout(shown.sheet.nodes);
      shown.view = { ...shown.view, structure: { ...shown.view.structure, layout } };
      void source.saveLayout(shown.view, layout).catch((error: unknown) => {
        shown.refusal = flawOf(error);
        paintActs(shown);
      });
    },
    pressed: (id) => (shown.linking && id ? link(shown, id) : choose(shown, id)),
    draws: (_, fromPort) => editable() && (fromPort || !!shown.linking),
    draft: (from, at) => shown.sheet.draft(from, at && toWorld(shown.camera, at), tp('structures.new_thread')),
    linked: (from, at) => linkDropped(shown, from, at),
  });
  for (const [type, down] of [['pointerdown', true], ['pointerup', false], ['pointercancel', false]] as const) {
    stage.addEventListener(type, () => { shown.pressing = down; });
  }
  el.onkeydown = (event: KeyboardEvent) => {
    if (event.key === 'Escape' && shown.linking) setLinking(shown, null);
  };
  return shown;
}

function refresh(shown: Screen, view: Loaded): void {
  const here = sheetLayout(shown.sheet.nodes);
  const there = view.structure.layout || {};
  const layout = { seats: { ...here.seats, ...there.seats }, threads: { ...here.threads, ...there.threads } };
  shown.view = view;
  shown.refusal = null;
  if (shown.selected && !shown.sheet.nodes.some((node) => node.id === shown.selected)) shown.selected = null;
  redrawSheet(shown, view.structure.plan, layout);
  for (const id of shown.linking || []) shown.sheet.box(id)?.classList.add('st-picked');
  if (shown.panel.hidden || shown.panel.contains(document.activeElement)) return;
  if (shown.list) {
    paintList(shown);
    void loadList(shown, shown.list);
  } else if (shown.selected && (shown.sheet.seat(shown.selected.slice(5)) || shown.sheet.thread(shown.selected.slice(7)))) paintChosen(shown);
  else choose(shown, null);
}

export async function loadStructures(): Promise<void> {
  const el = document.querySelector<HTMLElement>('#view-structures');
  if (!el) return;
  const loaded = await source.load();
  const view = loaded && withCrew(loaded);
  if (screen?.dirty && el.contains(screen.stage) && view && screen.view.id === view.id) {
    screen.view = withCrew({ ...screen.view, crews: view.crews, holders: view.holders, attention: view.attention });
    if (view.version === screen.view.version) {
      screen.view = { ...screen.view, request: view.request };
      paintActs(screen);
    }
    return;
  }
  const reveal = unfoldAimed();
  if (!loaded) {
    screen = null;
    const paintEmpty = (): void => {
      if (screen) return;
      appendAll(clear(el), [emptySheet(phone() ? null : () => start(el), archivedSection(shelfOf(shelfHost, paintEmpty), false))]);
    };
    paintEmpty();
    reveal?.(paintEmpty, el);
    return;
  }
  show(el, loaded);
  if (!reveal || !screen) return;
  const shown: Screen = screen;
  openList(shown, 'structures');
  reveal(() => paintList(shown), el);
}

const cameraInsets = (shown: Screen): { top: number; right: number } =>
  ({ top: 88, right: !phone() && !shown.panel.hidden ? shown.panel.offsetWidth : 0 });

function show(el: HTMLElement, loaded: Loaded): void {
  const view = withCrew(loaded);
  const signature = signatureOf(view);
  const kept = screen && el.contains(screen.stage) && screen.view.id === view.id && screen.lang === document.documentElement.lang;
  if (!screen || !kept) {
    screen = build(el, view, signature);
    paintActs(screen);
  } else if (screen.signature !== signature && !screen.pressing && !screen.sending) refresh(screen, view);
  if (!screen.opened && screen.stage.clientWidth) {
    screen.opened = true;
    makeRoom(screen);
    const insets = cameraInsets(screen);
    const top = Math.max(insets.top, screen.title.offsetTop + screen.title.offsetHeight || 0);
    const size = viewSize(screen.stage);
    const camera = openingCamera(screen.sheet.nodes, { width: Math.max(0, size.width - insets.right), height: Math.max(0, size.height - top) }, phone());
    setCamera(screen, { ...camera, y: camera.y + top });
  }
}

addEventListener('odea:lang', () => {
  if (screen) void loadStructures();
});
