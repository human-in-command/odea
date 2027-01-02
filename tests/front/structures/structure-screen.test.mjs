import { test } from 'node:test';
import assert from 'node:assert/strict';
import { installFakeDom } from '../decks/fake-dom.mjs';

installFakeDom(() => ({ body: {} }));
const view = document.createElement('section');
view.id = 'view-structures';
document.body.appendChild(view);

const { loadStructures } = await import('../../../web/js/structures/structures.ts');
const { source } = await import('../../../web/js/structures/structure-source.ts');
const { server } = await import('./structure-memory.mjs');
const { tp } = await import('../../../web/js/i18n/i18n-pure.ts');
const { readyText } = await import('../../../web/js/structures/structure-waiting-pure.ts');

await loadStructures();
const stage = view.querySelector('.st-stage');
const panel = view.querySelector('.st-panel');
Object.assign(stage, { clientWidth: 1600, clientHeight: 900, setPointerCapture() {}, getBoundingClientRect: () => ({ left: 0, top: 0 }) });
Object.assign(panel, { offsetWidth: 360, offsetHeight: 0 });
await loadStructures();

const node = (id) => view.querySelectorAll('.st-node').find((box) => box.dataset.node === id);
const pointer = (type, target, x, y) =>
  stage.dispatchEvent({ type, target, button: 0, pointerId: 1, clientX: x, clientY: y, preventDefault() {} });
const click = (target) => {
  pointer('pointerdown', target, 10, 10);
  pointer('pointerup', target, 10, 10);
};
const percent = () => view.querySelector('.st-percent').textContent;

test('the sheet draws every block, its links and the zoom', () => {
  assert.equal(view.querySelectorAll('.st-node').length, 17);
  assert.ok(view.querySelectorAll('g').length > 15);
  assert.ok(parseInt(percent(), 10) >= 85);
  assert.equal(view.querySelector('.st-world').dataset.level, 'mid');
  assert.match(node('seat:intake').textContent, /^Front desk.*2\/4/);
  assert.equal(panel.hidden, true);
});

test('a click on a seat opens its panel and fades what it does not touch', () => {
  click(node('seat:billing'));
  assert.equal(panel.hidden, false);
  assert.equal(panel.querySelector('textarea').value.startsWith('You handle invoices'), true);
  assert.ok(node('seat:billing').classList.contains('st-chosen'));
  assert.ok(node('seat:quality').classList.contains('st-dim'));
  assert.ok(!node('seat:lead').classList.contains('st-dim'));
  view.querySelector('.st-close').click();
  assert.equal(panel.hidden, true);
  assert.ok(!node('seat:quality').classList.contains('st-dim'));
});

test('editing a seat redraws its block and keeps it chosen', async () => {
  click(node('seat:billing'));
  const unlimited = panel.querySelectorAll('button').find((button) => button.dataset.field === 'held_by:2');
  unlimited.click();
  assert.match(node('seat:billing').textContent, /∞/);
  assert.ok(node('seat:billing').classList.contains('st-chosen'));
  assert.equal(server.view.version, 1);
  const act = (name) => view.querySelectorAll('button').find((button) => button.dataset.act === name);
  assert.equal(act('validate').disabled, true);
  act('save').click();
  await new Promise((done) => setImmediate(done));
  assert.equal(server.view.version, 2);
  assert.equal(server.view.structure.plan.seats.find((seat) => seat.key === 'billing').held_by, 'unlimited');
  assert.equal(act('save').disabled, true);
  const status = () => view.querySelector('.st-status').textContent;
  assert.equal(status(), 'brouillon enregistré');
  act('validate').click();
  await new Promise((done) => setImmediate(done));
  assert.equal(server.view.state, 'validated');
  assert.equal(status(), 'validée');
  view.querySelector('.st-close').click();
});

test('a click on a thread shows who wakes, who enters and how it ends', () => {
  click(node('thread:incident'));
  assert.equal(panel.hidden, false);
  assert.equal(panel.querySelector('input').getAttribute('value'), 'Ongoing incident');
  assert.match(panel.textContent, /après l’ouverture · Technical/);
  assert.match(panel.textContent, /Quality/);
  assert.equal(panel.querySelectorAll('li').length, 3);
  view.querySelector('.st-close').click();
  assert.equal(panel.hidden, true);
});

test('zooming changes what the blocks show, and a reload keeps it', async () => {
  const out = view.querySelector('.st-zoom').querySelectorAll('button')[0];
  out.click();
  out.click();
  const far = percent();
  assert.equal(view.querySelector('.st-world').dataset.level, 'far');
  assert.equal(node('seat:intake').textContent, 'Front desk2/4');
  await loadStructures();
  assert.equal(percent(), far);
});

test('a dragged block is saved with every position shown', async () => {
  const before = node('seat:intake').style.left;
  const other = node('seat:tech').style.left;
  pointer('pointerdown', node('seat:intake'), 10, 10);
  pointer('pointermove', node('seat:intake'), 210, 10);
  pointer('pointerup', node('seat:intake'), 210, 10);
  assert.notEqual(node('seat:intake').style.left, before);
  assert.equal(node('seat:tech').style.left, other);
  const { layout } = (await source.load()).structure;
  assert.equal(Object.keys(layout.seats).length, 6);
  assert.equal(Object.keys(layout.threads).length, 10);
  assert.equal(panel.hidden, true);
});

test('a seat and a thread are added from the tools, then removed', async () => {
  await loadStructures();
  const tool = (name) => view.querySelectorAll('button').find((button) => button.dataset.tool === name);
  const removeIt = () => panel.querySelectorAll('button').find((button) => button.dataset.field === 'remove').click();
  const count = () => view.querySelectorAll('.st-node').length;
  const before = count();
  tool('seat').click();
  assert.equal(count(), before + 2);
  const top = (id) => parseFloat(node(id).style.top);
  assert.ok(top('seat:seat-1') > top('seat:lead'));
  assert.ok(top('thread:thread-1') > top('seat:lead') && top('thread:thread-1') < top('seat:seat-1'));
  removeIt();
  assert.equal(count(), before);
  tool('thread').click();
  click(node('seat:billing'));
  assert.ok(node('seat:billing').classList.contains('st-picked'));
  click(node('seat:quality'));
  assert.ok(!node('seat:billing').classList.contains('st-picked'));
  assert.equal(count(), before + 1);
  assert.equal(panel.hidden, false);
  removeIt();
  assert.equal(count(), before);
});

test('a line drawn from one seat to another makes a thread between them', async () => {
  await loadStructures();
  const pills = () => view.querySelectorAll('.st-node').filter((box) => box.dataset.node.startsWith('thread:'));
  const before = pills().length;
  const world = view.querySelector('.st-world');
  const [x, y, scale] = world.style.transform.match(/-?[\d.]+/g).map(Number);
  const middle = (id) => {
    const box = node(id).style;
    return [x + (parseFloat(box.left) + parseFloat(box.width) / 2) * scale, y + (parseFloat(box.top) + parseFloat(box.height) / 2) * scale];
  };
  const port = view.querySelectorAll('circle').find((circle) => circle.getAttribute('data-port') === 'seat:billing');
  pointer('pointerdown', port, ...middle('seat:billing'));
  pointer('pointermove', port, ...middle('seat:quality'));
  assert.ok(view.querySelector('.st-draft'));
  pointer('pointerup', port, ...middle('seat:quality'));
  assert.equal(view.querySelector('.st-draft'), null);
  assert.equal(pills().length, before + 1);
  assert.match(panel.textContent, /Billing.*Quality/);
  view.querySelector('.st-close').click();
});

test('without a structure the tab shows how to start, with nothing to press yet', async () => {
  const { load } = source;
  source.load = async () => null;
  view.textContent = '';
  await loadStructures();
  source.load = load;
  assert.equal(view.querySelector('.st-stage'), null);
  assert.equal(view.querySelectorAll('li').length, 3);
  const buttons = view.querySelectorAll('button');
  assert.equal(buttons.length, 4);
  assert.equal(buttons.filter((button) => !button.disabled).length, 1);
});

const press = (target) => {
  const shown = view.querySelector('.st-stage');
  Object.assign(shown, { setPointerCapture() {}, getBoundingClientRect: () => ({ left: 0, top: 0 }) });
  for (const type of ['pointerdown', 'pointerup']) {
    shown.dispatchEvent({ type, target, button: 0, pointerId: 1, clientX: 10, clientY: 10, preventDefault() {} });
  }
};

test('reload is offered for a version conflict only, never for a refused plan', async () => {
  view.textContent = '';
  await loadStructures();
  const { save } = source;
  const act = (name) => view.querySelectorAll('button').find((button) => button.dataset.act === name);
  for (const [error, offered] of [['invalid_plan', false], ['stale_version', true]]) {
    source.save = async () => { throw { body: { error, why: 'No.', what_to_do: 'Fix.' } }; };
    press(node('seat:billing'));
    view.querySelector('.st-panel').querySelectorAll('button').find((button) => button.dataset.field === 'held_by:2').click();
    act('save').click();
    await new Promise((done) => setImmediate(done));
    assert.equal(Boolean(act('reload')), offered, error);
  }
  source.save = save;
});

test('a waiting change is listed with its seats, and applied at once on request', async () => {
  const { load, applyWaiting } = source;
  const waiting_change = { change_id: 9, gesture: 'remove', structure_id: 1, version: 2, since: new Date().toISOString(),
    seats: [{ seat: 'billing', name: 'Billing', sessions: 'every', ready: 1, expected: 2 }] };
  const crew = { id: 4, name: 'Shop', mode: 'block', version: 1, holders: { billing: 2 } };
  let waits = true;
  const applied = [];
  source.load = async () => ({ ...server.view, crews: [waits ? { ...crew, waiting_change } : crew] });
  source.applyWaiting = async (id) => { applied.push(id); waits = false; };
  await freshSheet();
  assert.match(view.querySelector('.st-notice').textContent, /En attente : Shop/);
  named('crews').click();
  await tick();
  assert.match(view.querySelector('.st-panel').textContent, /Retrait en attente.*Billing : 1 sur 2 prêts/);
  assert.equal(readyText({ ready: 0, expected: 1 }), '0 sur 1 prêt');
  source.applyWaiting = async () => { throw { body: { error: 'conflict', why: 'Nothing waits.' } }; };
  act('apply-now').click();
  await tick();
  assert.ok(view.querySelector('.st-panel').textContent.includes(tp('structures.problem_failed')));
  source.applyWaiting = async (id) => { applied.push(id); waits = false; };
  act('apply-now').click();
  await tick();
  await tick();
  assert.deepEqual(applied, [4]);
  assert.equal(act('apply-now'), undefined);
  assert.equal(view.querySelector('.st-notice').hidden, true);
  Object.assign(source, { load, applyWaiting });
});

test('the lists open in the panel, and a chosen crew shows its holders', async () => {
  view.textContent = '';
  const { load, versions, repositories } = source;
  const crew = (id, name, mode, held) => ({ id, name, mode, version: 1, repository_id: 7, holders: { billing: held } });
  source.load = async () => ({ ...server.view, holders: undefined, crews: [crew(1, 'North', 'block', 1), crew(2, 'South', 'observe', 2)] });
  source.versions = async () => [{ number: 1, state: 'validated', created_at: '2020-01-02T03:04:00Z', reason: 'First.' }];
  source.repositories = async () => ({ 7: 'demo-shop' });
  await loadStructures();
  const button = (name) => view.querySelectorAll('button').find((found) => found.dataset.list === name);
  const shownPanel = () => view.querySelector('.st-panel');
  assert.match(button('versions').textContent, /Versions · \d/);
  assert.match(button('crews').textContent, /· 2/);
  button('versions').click();
  await new Promise((done) => setImmediate(done));
  assert.match(shownPanel().textContent, /Version 1.*validée.*Toi.*suivie par North et South.*First\./);
  button('crews').click();
  await new Promise((done) => setImmediate(done));
  assert.match(shownPanel().textContent, /North.*bloque.*projet demo-shop.*1 agent en poste/);
  assert.match(node('seat:billing').textContent, /1\/∞/);
  view.querySelectorAll('button').find((found) => String(found.dataset.crew) === '2').click();
  assert.match(node('seat:billing').textContent, /2\/∞/);
  button('crews').click();
  assert.equal(shownPanel().hidden, true);
  Object.assign(source, { load, versions, repositories });
});

const freshSheet = async () => {
  view.textContent = '';
  await loadStructures();
};
const named = (name) => view.querySelectorAll('button').find((button) => button.dataset.list === name);
const act = (name) => view.querySelectorAll('button').find((button) => button.dataset.act === name);
const tick = () => new Promise((done) => setImmediate(done));

test('a refresh keeps the panel open while agents come and go', async () => {
  await freshSheet();
  const { load } = source;
  press(node('seat:billing'));
  assert.equal(view.querySelector('.st-panel').hidden, false);
  source.load = async () => ({ ...server.view, crews: [{ id: 1, name: 'North', mode: 'block', version: 1, holders: { billing: 1 } }] });
  const stageBefore = view.querySelector('.st-stage');
  await loadStructures();
  assert.equal(view.querySelector('.st-stage'), stageBefore);
  assert.equal(view.querySelector('.st-panel').hidden, false);
  assert.match(node('seat:billing').textContent, /1\//);
  source.load = load;
});

test('saving twice sends once, and then sends the positions', async () => {
  await freshSheet();
  const { save } = source;
  let sent = 0;
  let release;
  source.save = (loaded) => {
    sent += 1;
    return new Promise((done) => { release = () => done(save(loaded)); });
  };
  server.calls.length = 0;
  press(node('seat:billing'));
  view.querySelector('.st-panel').querySelectorAll('button').find((button) => button.dataset.field === 'held_by:2').click();
  assert.equal(view.querySelector('.st-status').textContent, 'brouillon');
  act('save').click();
  act('save').click();
  assert.equal(act('save').disabled, true);
  assert.equal(sent, 1);
  release();
  await tick();
  await tick();
  assert.deepEqual(server.calls, ['layout']);
  source.save = save;
});

test('the name opens the panel of the structure, and an empty purpose is shown there', async () => {
  await freshSheet();
  const { load } = source;
  const missing = { why: 'x', what_to_do: 'y', resource: 'structure', plan_problem: { code: 'structure_purpose' } };
  source.load = async () => ({ ...server.view, structure: { ...server.view.structure, purpose: '' }, missing });
  await freshSheet();
  act('show').click();
  const panel = view.querySelector('.st-panel');
  assert.equal(panel.hidden, false);
  assert.match(panel.textContent, /Structure.*À quoi elle sert/);
  const name = panel.querySelector('input');
  name.value = 'Help desk';
  name.dispatchEvent({ type: 'change' });
  assert.match(view.querySelector('.st-title').textContent, /Help desk/);
  assert.equal(view.querySelector('.st-status').textContent, 'brouillon');
  named('about').click();
  assert.equal(panel.hidden, true);
  source.load = load;
});

test('a name and a purpose typed while a save is on its way are kept', async () => {
  await freshSheet();
  const { save } = source;
  let release;
  source.save = (loaded) => new Promise((done) => { release = () => done(save(loaded)); });
  press(node('seat:billing'));
  view.querySelector('.st-panel').querySelectorAll('button').find((button) => button.dataset.field === 'held_by:2').click();
  act('save').click();
  named('about').click();
  const panel = view.querySelector('.st-panel');
  for (const [field, typed] of [['input', 'Front office'], ['textarea', 'Greets people.']]) {
    const entry = panel.querySelector(field);
    entry.value = typed;
    entry.dispatchEvent({ type: 'change' });
  }
  release();
  await tick();
  await tick();
  assert.match(view.querySelector('.st-title').textContent, /Front office/);
  assert.equal(view.querySelector('.st-status').textContent, 'brouillon');
  assert.equal(act('save').disabled, false);
  assert.equal(panel.querySelector('textarea').value, 'Greets people.');
  source.save = save;
});

test('a structure with 2+ crews cannot be archived, and one no crew follows sends its reason', async () => {
  const within = (tag) => view.querySelector('.st-panel').querySelectorAll(tag);
  const button = (name) => within('button').find((entry) => entry.dataset.act === name);
  const opened = async (crews) => {
    server.view = { ...server.view, crews };
    await freshSheet();
    named('about').click();
  };
  await opened([
    { id: 1, name: 'Shop', version: 1, mode: 'observe' },
    { id: 2, name: 'Desk', version: 1, mode: 'block' },
  ]);
  assert.equal(button('archive-open').disabled, true);
  assert.match(view.querySelector('.st-panel').textContent, /Shop.*Desk/);
  await opened([]);
  button('archive-open').click();
  within('input').find((input) => input.dataset.field === 'about:archive').value = ' Replaced ';
  button('archive').click();
  await tick();
  assert.ok(server.calls.includes(`archive ${server.view.id} Replaced`));
});

test('a version with a request shows the request, and cannot be validated', async () => {
  const { load } = source;
  const status = () => view.querySelector('.st-status').textContent;
  let request = { state: 'pending' };
  source.load = async () => ({ ...server.view, state: 'draft', request });
  await freshSheet();
  assert.equal(status(), tp('structures.request_pending'));
  assert.equal(act('validate').disabled, true);
  request = { state: 'refused', reason: 'Too many seats.' };
  await loadStructures();
  assert.equal(status(), tp('structures.request_refused'));
  assert.match(view.querySelector('.st-notice').textContent, /Too many seats\./);
  press(node('seat:billing'));
  const brief = view.querySelector('.st-panel').querySelector('textarea');
  brief.value = 'Typed while asked';
  brief.dispatchEvent({ type: 'change' });
  request = { state: 'outdated' };
  await loadStructures();
  assert.equal(status(), tp('structures.status_draft'));
  assert.equal(view.querySelector('.st-panel').querySelector('textarea').value, 'Typed while asked');
  act('save').click();
  await tick();
  source.load = load;
});

const seated = (held) => [{ id: 4, name: 'Shop', mode: 'block', version: 1, holders: { billing: held } }];
const inPanel = (name) => view.querySelector('.st-panel').querySelectorAll('button').find((button) => button.dataset.act === name);

test('placing an agent keeps unsaved edits and shows the new count', async () => {
  await freshSheet();
  const { load, place } = source;
  let held = 0;
  source.load = async () => ({ ...server.view, holders: undefined, crews: seated(held) });
  source.place = async () => { held = 1; };
  server.running = [{ id: 9, name: 'codex', repo: 'demo', machine: 'box', state: 'idle' }];
  await loadStructures();
  press(node('seat:billing'));
  const brief = view.querySelector('.st-panel').querySelector('textarea');
  brief.value = 'Typed and not saved';
  brief.dispatchEvent({ type: 'change' });
  inPanel('seat-place').click();
  await tick();
  inPanel('seat-pick').click();
  await tick();
  assert.equal(view.querySelector('.st-panel').querySelector('textarea').value, 'Typed and not saved');
  assert.ok(act('save'));
  assert.match(node('seat:billing').textContent, /1\//);
  Object.assign(source, { load, place });
  delete server.running;
  act('save').click();
  await tick();
});

test('a phone reads a seat, and launches or places an agent in it', async () => {
  const { load } = source;
  const wide = globalThis.matchMedia;
  source.load = async () => ({ ...server.view, holders: undefined, crews: seated(0) });
  globalThis.matchMedia = () => ({ matches: true, addEventListener() {} });
  await freshSheet();
  press(node('seat:billing'));
  assert.equal(view.querySelector('.st-panel').querySelector('textarea'), null);
  assert.ok(inPanel('seat-launch'));
  assert.ok(inPanel('seat-place'));
  globalThis.matchMedia = wide;
  source.load = load;
});

test('the purpose field says who reads it', async () => {
  await freshSheet();
  view.querySelectorAll('button').find((button) => button.dataset.list === 'about').click();
  assert.match(view.querySelector('.st-panel').textContent, /Les agents lisent cette phrase pour savoir à qui s’adresser\./);
});

test('a phone offers no Validate, and still shows why a request was refused', async () => {
  const { load } = source;
  const wide = globalThis.matchMedia;
  source.load = async () => ({ ...server.view, state: 'draft', request: { state: 'refused', reason: 'Too many seats.' } });
  globalThis.matchMedia = () => ({ matches: true, addEventListener() {} });
  await freshSheet();
  assert.equal(Boolean(act('validate')), false);
  assert.equal(view.querySelector('.st-notice').hidden, false);
  assert.match(view.querySelector('.st-notice').textContent, /Too many seats\./);
  globalThis.matchMedia = wide;
  await freshSheet();
  assert.equal(Boolean(act('validate')), true);
  source.load = load;
});

test('a crew that follows an earlier version is counted and limited by it', async () => {
  const { load } = source;
  source.load = async () => ({ ...server.view, version: 9, holders: undefined, crews: [{ ...seated(1)[0], version: 7 }] });
  const { plan } = server.view.structure;
  server.followed = { structure: { plan: { ...plan, seats: plan.seats.map((seat) => (seat.key === 'billing' ? { ...seat, held_by: 1 } : seat)) } } };
  await freshSheet();
  press(node('seat:billing'));
  await tick();
  assert.ok(server.calls.includes(`version ${server.view.id} 7`));
  assert.equal(inPanel('seat-launch').disabled, true);
  server.followed = { structure: { plan: { ...plan, seats: plan.seats.filter((seat) => seat.key !== 'billing') } } };
  source.load = async () => ({ ...server.view, version: 9, holders: undefined, crews: [{ ...seated(0)[0], version: 8 }] });
  await freshSheet();
  press(node('seat:billing'));
  await tick();
  assert.equal(Boolean(inPanel('seat-launch')), false);
  assert.match(view.querySelector('.st-panel').textContent, /L’équipe suit la version 8, qui n’a pas ce poste\./);
  delete server.followed;
  source.load = load;
});

test('only a pending request keeps Validate off, and says where to answer', async () => {
  const { load } = source;
  for (const state of ['pending', 'refused', 'closed', 'outdated']) {
    source.load = async () => ({ ...server.view, state: 'draft', request: { state } });
    await freshSheet();
    assert.equal(act('validate').disabled, state === 'pending', state);
    assert.equal(view.querySelector('.st-notice').textContent.includes(tp('structures.request_answer')), state === 'pending', state);
  }
  source.load = load;
});

test('what needs attention is listed, marks its seat, and opens it', async () => {
  const { load } = source;
  await freshSheet();
  assert.equal(named('attention').hidden, true);
  const attention = [{ kind: 'seat_empty', next_step: 'place_session', since: '2027-01-01T00:00:00Z', crew_id: 4, crew_name: 'Shop', seat: 'billing' }];
  source.load = async () => ({ ...server.view, attention, holders: undefined, crews: seated(0) });
  await freshSheet();
  assert.equal(named('attention').textContent, `${tp('structures.attention')} · 1`);
  assert.ok(node('seat:billing').classList.contains('st-missing'));
  named('attention').click();
  assert.match(view.querySelector('.st-panel').textContent, /Personne ne tient/);
  view.querySelector('.st-panel').querySelectorAll('button').find((button) => button.dataset.act === 'settle').click();
  await tick();
  assert.ok(node('seat:billing').classList.contains('st-chosen'));
  assert.ok(inPanel('seat-place'));
  source.load = load;
  await freshSheet();
  assert.equal(named('attention').hidden, true);
});

test('crew_paused attention wraps primary Lift the pause and secondary Lower the minimum in st-card-acts and catches errors', async () => {
  const { load, resumeCrew } = source;
  const attention = [{ kind: 'crew_paused', next_step: 'lift_pause', since: '2027-01-01T00:00:00Z', crew_id: 4, crew_name: 'Shop', seat: 'billing' }];
  source.load = async () => ({ ...server.view, attention });
  await freshSheet();
  named('attention').click();
  const acts = view.querySelector('.st-panel .st-card-acts');
  assert.ok(acts, 'expected .st-card-acts wrapper when secondary action is present');
  const primary = acts.querySelector('button[data-act="settle"]');
  const secondary = acts.querySelector('button[data-act="settle-secondary"]');
  assert.ok(primary.classList.contains('primary'));
  assert.ok(secondary);
  source.resumeCrew = async () => { throw Object.assign(new Error('Refused by server'), { data: { why: 'Refused by server' } }); };
  primary.click();
  await tick();
  assert.equal(view.querySelector('.st-panel [role="status"]').textContent, 'Refused by server');
  assert.equal(primary.disabled, false);
  source.resumeCrew = resumeCrew;
  source.load = load;
  await freshSheet();
});

test('crew card shows Fill only when empty_seats > 0, disables when paused, and keeps the per-seat report across reload', async () => {
  const { load, fillCrew } = source;
  const wide = globalThis.matchMedia;
  let crews = [
    { id: 4, name: 'Shop', mode: 'block', version: 1, holders: { lead: 1 }, empty_seats: 2 },
    { id: 5, name: 'Full', mode: 'block', version: 1, holders: { lead: 1 }, empty_seats: 0 },
    { id: 6, name: 'Paused', mode: 'block', version: 1, holders: {}, empty_seats: 1, paused: true },
  ];
  let structureId = server.view.id;
  source.load = async () => ({ ...server.view, id: structureId, crews });
  const fillCalls = [];
  source.fillCrew = async (crew) => {
    fillCalls.push(crew);
    crews = crews.map((item) => (item.id === crew ? { ...item, holders: { lead: 1, billing: 1 }, empty_seats: 0 } : item));
    return {
      ...server.view,
      id: structureId,
      crews,
      fill: {
        crew_id: crew,
        seats: [
          { seat: 'billing', seat_name: 'Billing', status: 'launched', machine: 'workstation', level: 'standard' },
          { seat: 'quality', seat_name: 'Quality', status: 'failed', reason: 'no_machine' },
        ],
      },
    };
  };
  try {
    await freshSheet();
    named('crews').click();
    await tick();
    const fillButton = (id) => view.querySelector('.st-panel').querySelectorAll('button')
      .find((button) => button.dataset.act === 'fill-crew' && String(button.dataset.crew) === String(id));
    assert.ok(fillButton(4));
    assert.equal(fillButton(4).disabled, false);
    assert.equal(fillButton(5), undefined, 'full crew must not render a Fill button');
    assert.ok(fillButton(6));
    assert.equal(fillButton(6).disabled, true);
    assert.ok(view.querySelector('.st-panel').textContent.includes(tp('structures.fill_paused')));

    globalThis.matchMedia = () => ({ matches: true, addEventListener() {} });
    await freshSheet();
    named('crews').click();
    await tick();
    assert.ok(fillButton(4));
    assert.equal(fillButton(4).disabled, false);

    fillButton(4).click();
    await tick();
    await tick();
    assert.deepEqual(fillCalls, [4]);
    assert.equal(fillButton(4), undefined);
    const reportText = () => view.querySelector('.st-panel .st-fill-report')?.textContent || '';
    assert.match(reportText(), /Billing/);
    assert.match(reportText(), /workstation/);
    assert.match(reportText(), /Quality/);
    assert.ok(reportText().includes(tp('structures.fill_reason_no_machine')));

    await loadStructures();
    assert.match(reportText(), /Billing/);

    crews = crews.map((item) => (item.id === 4 ? { ...item, empty_seats: 1 } : item));
    await loadStructures();
    source.fillCrew = async (crew) => {
      fillCalls.push(crew);
      crews = crews.map((item) => (item.id === crew ? { ...item, empty_seats: 0 } : item));
      return {
        ...server.view,
        id: structureId,
        crews,
        fill: { crew_id: crew, seats: [{ seat: 'quality', seat_name: 'Quality', status: 'launched', machine: 'box', level: 'expert' }] },
      };
    };
    fillButton(4).click();
    await tick();
    await tick();
    assert.deepEqual(fillCalls, [4, 4]);
    assert.doesNotMatch(reportText(), /Billing/);
    assert.match(reportText(), /Quality/);
    assert.match(reportText(), /box/);

    structureId = server.view.id + 100;
    await loadStructures();
    named('crews').click();
    await tick();
    assert.equal(view.querySelector('.st-panel .st-fill-report'), null);
  } finally {
    globalThis.matchMedia = wide;
    Object.assign(source, { load, fillCrew });
    await freshSheet();
  }
});

test('crew card Fill displays a 409 pause refusal via flawOf(error).why', async () => {
  const { load, fillCrew } = source;
  source.load = async () => ({
    ...server.view,
    crews: [{ id: 4, name: 'Shop', mode: 'block', version: 1, holders: {}, empty_seats: 1 }],
  });
  source.fillCrew = async () => {
    throw { status: 409, body: { error: 'structure_refuses', why: 'Crew is paused on server.', what_to_do: 'Resume it.' } };
  };
  try {
    await freshSheet();
    named('crews').click();
    await tick();
    inPanel('fill-crew').click();
    await tick();
    assert.equal(view.querySelector('.st-panel .st-fill-error').textContent, 'Crew is paused on server.');
    assert.equal(inPanel('fill-crew').disabled, false);
  } finally {
    Object.assign(source, { load, fillCrew });
    await freshSheet();
  }
});

test('seat_empty attention card offers Fill for unpaused crews, shows per-seat report or 409 error, and hides Fill when paused', async () => {
  const { load, fillCrew } = source;
  let crews = [{ id: 4, name: 'Shop', mode: 'block', version: 1, holders: {}, empty_seats: 2 }];
  let attention = [{ kind: 'seat_empty', next_step: 'place_session', since: '2027-01-01T00:00:00Z', crew_id: 4, crew_name: 'Shop', seat: 'billing' }];
  source.load = async () => ({ ...server.view, attention, crews });
  try {
    await freshSheet();
    named('attention').click();
    assert.ok(inPanel('fill-crew'));
    assert.ok(inPanel('settle'));

    source.fillCrew = async () => {
      throw { status: 409, body: { error: 'structure_refuses', why: 'Crew paused meanwhile.', what_to_do: 'Lift pause.' } };
    };
    inPanel('fill-crew').click();
    await tick();
    assert.equal(view.querySelector('.st-panel .st-card .st-fill-error').textContent, 'Crew paused meanwhile.');

    source.fillCrew = async (crew) => ({
      ...server.view,
      attention,
      crews,
      fill: {
        crew_id: crew,
        seats: [
          { seat: 'billing', seat_name: 'Billing', status: 'launched', machine: 'workstation', level: 'expert' },
          { seat: 'quality', seat_name: 'Quality', status: 'failed', reason: 'level_max' },
        ],
      },
    });
    inPanel('fill-crew').click();
    await tick();
    await tick();
    const cardText = view.querySelector('.st-panel .st-card').textContent;
    assert.match(cardText, /Billing/);
    assert.match(cardText, /workstation/);
    assert.ok(cardText.includes(tp('structures.fill_reason_level_max')));
    assert.ok(inPanel('settle'));

    source.fillCrew = async (crew) => {
      attention = [];
      return {
        ...server.view,
        attention,
        crews,
        fill: { crew_id: crew, seats: [{ seat: 'quality', seat_name: 'Quality', status: 'launched', machine: 'box', level: 'standard' }] },
      };
    };
    inPanel('fill-crew').click();
    await tick();
    await tick();
    assert.match(view.querySelector('.st-panel .st-fill-report').textContent, /Quality.*box/);

    attention = [{ kind: 'seat_empty', next_step: 'place_session', since: '2027-01-01T00:00:00Z', crew_id: 4, crew_name: 'Shop', seat: 'billing' }];
    crews = [{ id: 4, name: 'Shop', mode: 'block', version: 1, holders: {}, empty_seats: 2, paused: true }];
    await freshSheet();
    named('attention').click();
    assert.equal(inPanel('fill-crew'), undefined);
    assert.ok(inPanel('settle'));
  } finally {
    Object.assign(source, { load, fillCrew });
    await freshSheet();
  }
});

test('Crews panel installs a crew on desktop only, sends validated_version, preserves inputs on error, and shows the fill report', async () => {
  const { load, repositories, installCrew } = source;
  const wide = globalThis.matchMedia;
  let crews = [{ id: 1, name: 'Existing', mode: 'observe', version: 2, holders: { billing: 1 }, empty_seats: 0 }];
  let archivedAt;
  source.load = async () => ({
    ...server.view,
    version: 3,
    validated_version: 2,
    ...(archivedAt ? { archived_at: archivedAt } : {}),
    crews,
  });
  source.repositories = async () => ({ 9: 'Zeta', 4: 'Alpha' });
  const sent = [];
  try {
    globalThis.matchMedia = () => ({ matches: true, addEventListener() {} });
    await freshSheet();
    named('crews').click();
    await tick();
    assert.equal(inPanel('install-open'), undefined);

    globalThis.matchMedia = wide;
    archivedAt = '2027-01-01T00:00:00Z';
    await freshSheet();
    named('crews').click();
    await tick();
    assert.equal(inPanel('install-open'), undefined);

    archivedAt = undefined;
    await freshSheet();
    named('crews').click();
    await tick();
    assert.ok(inPanel('install-open'));
    assert.equal(view.querySelector('.st-panel .st-install-form'), null);

    inPanel('install-open').click();
    const form = () => view.querySelector('.st-panel .st-install-form');
    assert.ok(form());
    const options = form().querySelector('select').querySelectorAll('option').map((opt) => [opt.getAttribute('value'), opt.textContent]);
    assert.deepEqual(options, [['', tp('structures.install_no_repository')], ['4', 'Alpha'], ['9', 'Zeta']]);
    inPanel('install-cancel').click();
    assert.equal(form(), null);

    inPanel('install-open').click();
    inPanel('install-submit').click();
    await tick();
    assert.equal(sent.length, 0);
    assert.equal(form().querySelector('.st-fill-error').textContent, tp('structures.problem_crew_name'));

    const nameInput = form().querySelector('input');
    const repoSelect = form().querySelector('select');
    nameInput.value = 'Support Desk';
    repoSelect.value = '4';
    form().querySelectorAll('button').find((button) => button.dataset.field === 'install:mode:1').click();
    source.installCrew = async (id, body) => {
      sent.push({ id, body });
      throw { status: 409, body: { error: 'structure_refuses', why: 'Name already taken.', what_to_do: 'Pick another.' } };
    };
    inPanel('install-submit').click();
    await tick();
    assert.deepEqual(sent.at(-1), { id: server.view.id, body: { name: 'Support Desk', version: 2, mode: 'block', repository_id: 4 } });
    assert.equal(form().querySelector('.st-fill-error').textContent, 'Name already taken.');
    assert.equal(nameInput.value, 'Support Desk');
    assert.equal(repoSelect.value, '4');
    assert.equal(inPanel('install-submit').disabled, false);

    source.installCrew = async (id, body) => {
      sent.push({ id, body });
      crews = [...crews, { id: 8, name: body.name, mode: body.mode, version: body.version, repository_id: body.repository_id, holders: { billing: 1 }, empty_seats: 0 }];
      return {
        ...server.view,
        version: 3,
        validated_version: 2,
        crews,
        fill: {
          crew_id: 8,
          seats: [
            { seat: 'billing', seat_name: 'Billing', status: 'launched', machine: 'workstation', level: 'standard' },
            { seat: 'quality', seat_name: 'Quality', status: 'failed', reason: 'no_machine' },
          ],
        },
      };
    };
    inPanel('install-submit').click();
    await tick();
    await tick();
    assert.equal(form(), null);
    const chosen = view.querySelector('.st-panel').querySelectorAll('button').find((button) => String(button.dataset.crew) === '8');
    assert.ok(chosen);
    assert.equal(chosen.getAttribute('aria-pressed'), 'true');
    const report = view.querySelector('.st-panel .st-fill-report')?.textContent || '';
    assert.match(report, /Billing/);
    assert.match(report, /workstation/);
    assert.ok(report.includes(tp('structures.fill_reason_no_machine')));

    inPanel('install-open').click();
    form().querySelector('input').value = 'No Repo Crew';
    source.installCrew = async (id, body) => {
      sent.push({ id, body });
      crews = [...crews, { id: 12, name: body.name, mode: body.mode, version: body.version, holders: {}, empty_seats: 1 }];
      return { ...server.view, version: 3, validated_version: 2, crews };
    };
    inPanel('install-submit').click();
    await tick();
    await tick();
    assert.deepEqual(sent.at(-1), { id: server.view.id, body: { name: 'No Repo Crew', version: 2, mode: 'observe' } });
    const added = view.querySelector('.st-panel').querySelectorAll('button').find((button) => String(button.dataset.crew) === '12');
    assert.ok(added);
    assert.equal(added.getAttribute('aria-pressed'), 'true');
  } finally {
    globalThis.matchMedia = wide;
    Object.assign(source, { load, repositories, installCrew });
    await freshSheet();
  }
});

test('Crews panel dissolves a crew with factual preview, hides Fill in WaitingRemove, and cancels waiting removal', async () => {
  const { load, removalPreview, removeCrew, cancelWaiting } = source;
  const wide = globalThis.matchMedia;
  const waiting = { change_id: 21, gesture: 'remove', structure_id: server.view.id, version: 1, since: new Date().toISOString(), seats: [] };
  let crews = [{ id: 4, name: 'Shop', mode: 'block', version: 1, holders: { billing: 1 }, empty_seats: 1 }];
  const sent = [];
  const preview = {
    crew_id: 4, crew_name: 'Shop', structure_id: server.view.id, structure_name: 'Support',
    active_crew_count: 1, waiting_removal: false,
    stopping_sessions: [{ session_id: 9, seat_name: 'Billing', machine_name: 'workstation', state: 'active' }],
    freed_sessions: [], closing_threads: [{ thread_id: 3, subject: 'Billing', plan_object: 'thread', plan_key: 'billing' }],
    detached_threads: [], pending_agreements: 0, open_requests: 1, scheduled_wakeups: 1, offline_machines: [],
  };
  source.load = async () => ({ ...server.view, crews });
  source.removalPreview = async (id) => {
    sent.push(['preview', id]);
    return preview;
  };
  try {
    globalThis.matchMedia = () => ({ matches: true, addEventListener() {} });
    await freshSheet();
    named('crews').click();
    await tick();
    assert.equal(inPanel('dissolve-open'), undefined);

    globalThis.matchMedia = wide;
    await freshSheet();
    named('crews').click();
    await tick();
    assert.ok(inPanel('dissolve-open'));
    assert.ok(inPanel('fill-crew'));

    source.removalPreview = async () => { throw { status: 409, body: { error: 'conflict', why: 'Preview unavailable.' } }; };
    inPanel('dissolve-open').click();
    await tick();
    assert.equal(view.querySelector('.st-panel .st-fill-error').textContent, 'Preview unavailable.');
    source.removalPreview = async (id) => { sent.push(['preview', id]); return preview; };
    inPanel('dissolve-retry').click();
    await tick();
    const panelText = view.querySelector('.st-panel').textContent;
    assert.match(panelText, /Billing/);
    assert.match(panelText, /workstation/);
    assert.ok(panelText.includes(tp('structures.removal_local_files_note')));

    const reason = view.querySelector('.st-panel input[data-field="dissolve:reason"]');
    reason.value = 'Mission complete';
    source.removeCrew = async (id, body) => {
      sent.push(['remove', id, body]);
      throw { status: 409, body: { error: 'conflict', why: 'Already waiting.' } };
    };
    inPanel('dissolve-graceful').click();
    await tick();
    assert.deepEqual(sent.at(-1), ['remove', 4, { reason: 'Mission complete', apply_now: false }]);
    assert.equal(view.querySelector('.st-panel .st-fill-error').textContent, 'Already waiting.');
    assert.equal(reason.value, 'Mission complete');
    assert.equal(inPanel('dissolve-graceful').disabled, false);

    source.removeCrew = async (id, body) => {
      sent.push(['remove', id, body]);
      crews = [{ ...crews[0], waiting_change: waiting }];
      return { ...server.view, crews };
    };
    inPanel('dissolve-graceful').click();
    await tick();
    await tick();
    assert.equal(inPanel('dissolve-open'), undefined);
    assert.equal(inPanel('fill-crew'), undefined);
    assert.ok(inPanel('apply-now'));
    assert.ok(inPanel('cancel-waiting'));

    source.cancelWaiting = async (id) => {
      sent.push(['cancel', id]);
      crews = [{ id: 4, name: 'Shop', mode: 'block', version: 1, holders: { billing: 1 }, empty_seats: 1 }];
      return { ...server.view, crews };
    };
    inPanel('cancel-waiting').click();
    await tick();
    await tick();
    assert.deepEqual(sent.at(-1), ['cancel', 4]);
    assert.ok(inPanel('dissolve-open'));
    assert.ok(inPanel('fill-crew'));

    inPanel('dissolve-open').click();
    await tick();
    source.removeCrew = async (id, body) => {
      sent.push(['remove', id, body]);
      crews = [];
      return { ...server.view, crews };
    };
    inPanel('dissolve-now').click();
    await tick();
    await tick();
    assert.deepEqual(sent.at(-1), ['remove', 4, { apply_now: true }]);
    assert.equal(inPanel('dissolve-open'), undefined);
  } finally {
    globalThis.matchMedia = wide;
    Object.assign(source, { load, removalPreview, removeCrew, cancelWaiting });
    await freshSheet();
  }
});

test('About panel archives a structure with 1 active crew via factual preview (graceful or immediate transaction)', async () => {
  const { load, removalPreview, removeCrew, archive } = source;
  let crews = [{ id: 4, name: 'Shop', mode: 'block', version: 1, holders: { billing: 1 } }];
  const sent = [];
  source.load = async () => ({ ...server.view, crews });
  source.removalPreview = async (id) => {
    sent.push(['preview', id]);
    return {
      crew_id: id, crew_name: 'Shop', structure_id: server.view.id, structure_name: 'Support',
      active_crew_count: 1, waiting_removal: false,
      stopping_sessions: [{ session_id: 5, seat_name: 'Billing', machine_name: 'box', state: 'active' }],
      freed_sessions: [], closing_threads: [], detached_threads: [],
      pending_agreements: 0, open_requests: 0, scheduled_wakeups: 0, offline_machines: [],
    };
  };
  try {
    await freshSheet();
    named('about').click();
    assert.equal(inPanel('archive-open').disabled, false);
    assert.equal(inPanel('archive-open').textContent, tp('structures.archive_with_crew'));

    inPanel('archive-open').click();
    await tick();
    assert.deepEqual(sent.at(-1), ['preview', 4]);
    assert.match(view.querySelector('.st-panel').textContent, /Billing.*box/);
    assert.ok(view.querySelector('.st-panel').textContent.includes(tp('structures.removal_local_files_note')));

    view.querySelector('.st-panel input[data-field="about:archive"]').value = 'Replacing soon';
    source.removeCrew = async (id, body) => {
      sent.push(['remove', id, body]);
      return { ...server.view, crews };
    };
    inPanel('archive-graceful').click();
    await tick();
    await tick();
    assert.deepEqual(sent.at(-1), ['remove', 4, { reason: 'Replacing soon', apply_now: false }]);
    assert.ok(view.querySelector('.st-panel').textContent.includes(tp('structures.archive_waiting_note', { crew: 'Shop' })));

    inPanel('archive-open').click();
    await tick();
    view.querySelector('.st-panel input[data-field="about:archive"]').value = 'Retiring';
    source.archive = async (id, reason, dissolveOnlyCrew) => {
      sent.push(['archive', id, reason, Boolean(dissolveOnlyCrew)]);
    };
    inPanel('archive-dissolve').click();
    await tick();
    await tick();
    assert.deepEqual(sent.at(-1), ['archive', server.view.id, 'Retiring', true]);
  } finally {
    Object.assign(source, { load, removalPreview, removeCrew, archive });
    await freshSheet();
  }
});

test('Crews panel switches mode, pauses in block mode, resumes or lifts pause, and shows 409 reasons', async () => {
  const { load, switchMode, pauseCrew, resumeCrew } = source;
  let crews = [{ id: 4, name: 'Shop', mode: 'observe', version: 1, holders: { billing: 1 } }];
  const sent = [];
  source.load = async () => ({ ...server.view, crews });
  try {
    await freshSheet();
    named('crews').click();
    await tick();

    assert.equal(inPanel('crew-pause'), undefined);
    assert.equal(inPanel('crew-resume'), undefined);

    source.switchMode = async () => {
      throw { status: 409, body: { error: 'conflict', why: 'Mode locked.' } };
    };
    const blockBtn = view.querySelector('.st-panel button[data-act="crew-mode"][data-mode="block"]');
    blockBtn.click();
    assert.equal(blockBtn.disabled, true);
    await tick();
    assert.equal(blockBtn.disabled, false);
    assert.equal(view.querySelector('.st-panel .st-crew-error').textContent, 'Mode locked.');

    source.switchMode = async (id, mode) => {
      sent.push(['mode', id, mode]);
      crews = [{ ...crews[0], mode }];
      return { ...server.view, crews };
    };
    blockBtn.click();
    await tick();
    assert.deepEqual(sent.at(-1), ['mode', 4, 'block']);
    assert.ok(inPanel('crew-pause'));

    source.pauseCrew = async (id) => {
      sent.push(['pause', id]);
      crews = [{ ...crews[0], paused: true, paused_manually: true }];
      return { ...server.view, crews };
    };
    inPanel('crew-pause').click();
    await tick();
    assert.deepEqual(sent.at(-1), ['pause', 4]);
    assert.ok(view.querySelector('.st-panel .st-paused'));
    assert.equal(inPanel('crew-resume').textContent, tp('structures.resume_crew'));

    source.resumeCrew = async (id, liftAbsence) => {
      sent.push(['resume', id, liftAbsence]);
      crews = [{ ...crews[0], paused: true, pausing_seats: ['billing'] }];
      return { ...server.view, crews };
    };
    inPanel('crew-resume').click();
    await tick();
    assert.deepEqual(sent.at(-1), ['resume', 4, false]);
    assert.equal(inPanel('crew-resume').textContent, tp('structures.lift_pause'));

    source.resumeCrew = async (id, liftAbsence) => {
      sent.push(['resume', id, liftAbsence]);
      crews = [{ ...crews[0], paused: false, pausing_seats: [] }];
      return { ...server.view, crews };
    };
    inPanel('crew-resume').click();
    await tick();
    assert.deepEqual(sent.at(-1), ['resume', 4, true]);
    assert.equal(view.querySelector('.st-panel .st-paused'), null);

    crews = [{ ...crews[0], paused: true, waiting_change: { change_id: 9, gesture: 'remove', structure_id: server.view.id, version: 1, since: new Date().toISOString(), seats: [] } }];
    await freshSheet();
    named('crews').click();
    await tick();
    assert.equal(inPanel('crew-mode'), undefined);
    assert.equal(inPanel('crew-resume'), undefined);
    assert.equal(view.querySelector('.st-panel .st-paused'), null);
  } finally {
    Object.assign(source, { load, switchMode, pauseCrew, resumeCrew });
    await freshSheet();
  }
});

test('Sheet marks mayEnter lines with st-may-enter and shows thread goal at near zoom', async () => {
  const { load } = source;
  source.load = async () => ({
    ...server.view,
    structure: {
      ...server.view.structure,
      plan: {
        seats: [{ key: 'billing', name: 'Billing', levels: { highest: 'standard' }, held_by: 1, questions_owner: false, answer_within: '1h', sessions_end: 'when_stopped' }],
        threads: [{ key: 'triage', name: 'Triage', goal: 'Sort requests', participants: [{ party: 'seat', seat: 'billing', entry: 'may_enter', woken_by_all: false }], end: { kind: 'never' } }],
      },
    },
  });
  try {
    await freshSheet();
    const strokes = [...view.querySelectorAll('path')];
    assert.ok(strokes.some((el) => (el.getAttribute('class') || '').includes('st-may-enter')));
    const zoomIn = view.querySelector(`.st-zoom button[aria-label="${tp('structures.zoom_in')}"]`);
    for (let i = 0; i < 6; i += 1) zoomIn.click();
    assert.equal(view.querySelector('.st-world').dataset.level, 'near');
    const goals = [...view.querySelectorAll('.st-thread .st-goal')].map((el) => el.textContent);
    assert.deepEqual(goals, ['Sort requests']);
  } finally {
    source.load = load;
    await freshSheet();
  }
});

test('Crews panel supports replace structure, documents override, and top bar shows paused chip', async () => {
  const { load, list, versions, replaceCrew, setCrewDocuments } = source;
  const sent = [];
  let crews = [{ id: 4, name: 'Support', version: 1, mode: 'block', paused: true, pausing_seats: [], holders: {}, documents: { guide: { id: 77, title: 'Guide' } } }];
  source.load = async () => ({
    ...server.view,
    documents: { guide: { id: 12, title: 'Guide' } },
    crews,
  });
  source.list = async () => [
    { id: 1, name: 'Support', state: 'validated', version: 1, crews: 1 },
    { id: 9, name: 'Support v2', state: 'validated', version: 3, crews: 0 },
  ];
  source.versions = async (id) => (id === 9 ? [{ number: 3, state: 'validated', created_at: '2026-01-01T00:00:00Z' }, { number: 4, state: 'draft', created_at: '2026-01-02T00:00:00Z' }] : [{ number: 1, state: 'validated', created_at: '2026-01-01T00:00:00Z' }]);
  source.replaceCrew = async (crew, body) => {
    sent.push(['replace', crew, body]);
    return { ...server.view, crews };
  };
  source.setCrewDocuments = async (crew, documents) => {
    sent.push(['docs', crew, documents]);
    return { ...server.view, crews };
  };
  try {
    await freshSheet();
    const pausedChip = view.querySelector('.st-title [data-act="paused-chip"]');
    assert.ok(pausedChip && !pausedChip.hidden);
    pausedChip.click();
    await tick();
    assert.equal(view.querySelector('.st-panel').hidden, false);

    inPanel('replace-open').click();
    await tick();
    const structSelect = view.querySelector('[data-field="replace:structure"]');
    structSelect.value = '9';
    structSelect.dispatchEvent({ type: 'change' });
    await tick();
    assert.equal(view.querySelector('[data-field="replace:version"]').value, '3');
    view.querySelector('[data-field="replace:reason"]').value = 'Upgrade';
    inPanel('replace-graceful').click();
    await tick();
    assert.deepEqual(sent.find((item) => item[0] === 'replace'), ['replace', 4, { structure_id: 9, version: 3, apply_now: false, reason: 'Upgrade' }]);

    inPanel('crew-docs-open').click();
    const docInput = view.querySelector('[data-field="crew-doc:guide"]');
    assert.equal(docInput.value, '77');
    docInput.value = '88';
    inPanel('crew-docs-save').click();
    await tick();
    assert.deepEqual(sent.find((item) => item[0] === 'docs'), ['docs', 4, { guide: 88 }]);

    inPanel('crew-docs-open').click();
    inPanel('crew-docs-default').click();
    await tick();
    assert.deepEqual(sent.at(-1), ['docs', 4, {}]);
  } finally {
    Object.assign(source, { load, list, versions, replaceCrew, setCrewDocuments });
    await freshSheet();
  }
});

test('About panel allows pasting a valid plan JSON as dirty draft without saving', async () => {
  await freshSheet();
  const initialCalls = server.calls.length;
  view.querySelector('[data-list="about"]').click();
  inPanel('plan-json-open').click();
  const textarea = view.querySelector('[data-field="about:plan-json"]');
  textarea.value = '{not json';
  inPanel('plan-json-apply').click();
  assert.ok(view.querySelector('.st-panel .st-fill-error').textContent.length > 0);
  textarea.value = JSON.stringify({ seats: [{ key: 'only', name: 'Only Seat', levels: { highest: 'standard' }, held_by: 1, questions_owner: false, answer_within: '1h', sessions_end: 'when_delivered' }] });
  inPanel('plan-json-apply').click();
  assert.equal(view.querySelectorAll('.st-seat').length, 1);
  assert.equal(view.querySelector('[data-act="save"]').disabled, false);
  assert.equal(server.calls.length, initialCalls);
});
