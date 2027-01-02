import { test } from 'node:test';
import assert from 'node:assert/strict';
import { installFakeDom } from '../decks/fake-dom.mjs';
import { EXAMPLE } from './structure-example.mjs';

if (!globalThis.document) installFakeDom(() => ({ body: {} }));

const { editSeat } = await import('../../../web/js/structures/structure-edit-pure.ts');
const { editThread } = await import('../../../web/js/structures/structure-thread-edit-pure.ts');
const { paintSeatForm } = await import('../../../web/js/structures/structure-seat-form.ts');
const { paintPanel } = await import('../../../web/js/structures/structure-panel.ts');
const { opensToOutside } = await import('../../../web/js/structures/structure-model-pure.ts');
const { crewSeat } = await import('../../../web/js/structures/structure-seat-crew.ts');
const { paintThreadForm } = await import('../../../web/js/structures/structure-thread-form.ts');

const plan = EXAMPLE.structure.plan;
const seatOf = (next, key) => next.seats.find((seat) => seat.key === key);
const threadOf = (next, key) => [...next.threads, ...(next.templates || [])].find((thread) => thread.key === key);
const seated = (thread) => thread.participants.filter((one) => one.party === 'seat' && one.entry === 'present').length;
const standing = plan.threads.find((thread) => seated(thread) > 1);
const template = plan.templates[0];
const named = (box, tag, field) => box.querySelectorAll(tag).find((node) => node.dataset.field === field);

test('a seat moves under another or under the owner, and its temporary threads and requesters are set', () => {
  assert.equal(seatOf(editSeat(plan, 'billing', { field: 'above', value: 'intake' }), 'billing').above, 'intake');
  assert.equal('above' in seatOf(editSeat(plan, 'billing', { field: 'above', value: '' }), 'billing'), false);
  let next = editSeat({ seats: [{ key: 'one', held_by: 1 }] }, 'one', { field: 'temporary', template: 'rush', value: true });
  next = editSeat(next, 'one', { field: 'at_most', template: 'rush', value: 3 });
  next = editSeat(next, 'one', { field: 'requester', requester: 'outside', value: true });
  assert.deepEqual(seatOf(next, 'one').opens_threads, { total: 'unlimited', templates: [{ template: 'rush', at_most: 3 }], on_request_of: ['outside'] });
  next = editSeat(next, 'one', { field: 'at_most', template: 'rush', value: undefined });
  assert.deepEqual(seatOf(next, 'one').opens_threads.templates, [{ template: 'rush' }]);
  next = editSeat(next, 'one', { field: 'temporary', template: 'rush', value: false });
  assert.deepEqual(seatOf(next, 'one').opens_threads.templates, []);
});

test('a thread takes a participant, and pins a document once or removes it', () => {
  const joined = editThread(plan, standing.key, { field: 'joins', party: { party: 'owner_agents' } });
  assert.ok(threadOf(joined, standing.key).participants.some((one) => one.party === 'owner_agents' && one.entry === 'present'));
  let next = editThread(plan, standing.key, { field: 'pin', document: 'document-9' });
  next = editThread(next, standing.key, { field: 'pin', document: 'document-9' });
  assert.equal(threadOf(next, standing.key).documents.filter((key) => key === 'document-9').length, 1);
  next = editThread(next, standing.key, { field: 'unpin', document: 'document-9' });
  assert.equal(threadOf(next, standing.key).documents.includes('document-9'), false);
});

test('a fixed time wakes several seats on the ticked days, all ticked at first', () => {
  const panel = document.createElement('aside');
  const sent = [];
  paintThreadForm(panel, standing, false, plan, (change) => sent.push(change), () => {}, () => {}, {}, [], () => {});
  assert.equal(named(panel, 'select', 'wakeup_kind'), undefined);
  const fillAndOpen = () => {
    named(panel, 'button', 'wakeup_open').click();
    const kind = named(panel, 'select', 'wakeup_kind');
    kind.value = 'at';
    kind.dispatchEvent({ type: 'change' });
    named(panel, 'input', 'wakeup_time').value = '9:00';
    named(panel, 'input', 'wakeup_text').value = 'Look';
    for (const seat of panel.querySelectorAll('button').filter((button) => button.dataset.field?.startsWith('wakeup_seat:'))) {
      if (seat.getAttribute('aria-pressed') === 'false') seat.click();
    }
  };
  fillAndOpen();
  named(panel, 'button', 'wakeup_add').click();
  assert.equal(sent[0].value.at, '09:00');
  assert.equal(sent[0].value.days.length, 7);
  assert.ok(sent[0].value.seats.length > 1);
  assert.equal(named(panel, 'select', 'wakeup_kind'), undefined);
  fillAndOpen();
  const tick = (...days) => { for (const day of days) named(panel, 'button', `wakeup_day:${day}`).click(); };
  tick('tue', 'wed', 'thu', 'sat', 'sun');
  named(panel, 'button', 'wakeup_add').click();
  assert.deepEqual(sent[1].value.days, ['mon', 'fri']);
  fillAndOpen();
  tick('mon', 'wed', 'thu', 'fri', 'tue', 'sat', 'sun');
  named(panel, 'button', 'wakeup_add').click();
  assert.equal(sent.length, 2);
});

test('the pin list offers the documents not yet pinned on the thread', () => {
  const panel = document.createElement('aside');
  const pinned = [];
  const thread = { ...standing, documents: ['tone'] };
  paintThreadForm(panel, thread, false, plan, () => {}, () => {}, () => {}, { tone: { id: 1, title: 'Tone' } },
    [{ id: 1, title: 'Tone' }, { id: 2, title: 'Delays' }], (found) => pinned.push(found.id));
  assert.equal(named(panel, 'select', 'pin_add'), undefined);
  named(panel, 'button', 'pin_open').click();
  const select = named(panel, 'select', 'pin_add');
  assert.deepEqual(select.querySelectorAll('option').map((option) => option.textContent).slice(1), ['Delays']);
  select.value = '2';
  select.dispatchEvent({ type: 'change' });
  assert.deepEqual(pinned, [2]);
  assert.equal(named(panel, 'select', 'pin_add'), undefined);
});

test('wake-ups and pinned documents show existing items or none, keep add forms closed by default, and close on cancel', () => {
  const empty = { ...standing, wakeups: [], documents: [] };
  const panel = document.createElement('aside');
  paintThreadForm(panel, empty, false, plan, () => {}, () => {}, () => {}, {}, [{ id: 1, title: 'Tone' }], () => {});
  const fields = panel.querySelectorAll('.st-field');
  const wakeupsField = fields.find((node) => node.querySelectorAll('button').some((button) => button.dataset.field === 'wakeup_open'));
  const pinsField = fields.find((node) => node.querySelectorAll('button').some((button) => button.dataset.field === 'pin_open'));
  assert.equal(wakeupsField.querySelector('.st-note').textContent, 'aucun');
  assert.equal(pinsField.querySelector('.st-note').textContent, 'aucun');
  assert.equal(named(panel, 'select', 'wakeup_kind'), undefined);
  assert.equal(named(panel, 'select', 'pin_add'), undefined);

  named(panel, 'button', 'wakeup_open').click();
  assert.ok(named(panel, 'select', 'wakeup_kind'));
  assert.equal(named(panel, 'button', 'wakeup_open'), undefined);
  named(panel, 'button', 'wakeup_cancel').click();
  assert.equal(named(panel, 'select', 'wakeup_kind'), undefined);
  assert.ok(named(panel, 'button', 'wakeup_open'));

  named(panel, 'button', 'pin_open').click();
  assert.ok(named(panel, 'select', 'pin_add'));
  assert.equal(named(panel, 'button', 'pin_open'), undefined);
  named(panel, 'button', 'pin_cancel').click();
  assert.equal(named(panel, 'select', 'pin_add'), undefined);
  assert.ok(named(panel, 'button', 'pin_open'));

  const unaddable = { ...empty, participants: empty.participants.filter((participant) => participant.party !== 'seat') };
  paintThreadForm(panel, unaddable, false, plan, () => {}, () => {}, () => {}, {}, [], () => {});
  assert.equal(named(panel, 'button', 'wakeup_open'), undefined);
  assert.equal(named(panel, 'button', 'pin_open'), undefined);
});

test('a seat panel offers where it sits and the temporary threads it opens', () => {
  const panel = document.createElement('aside');
  const sent = [];
  const seat = plan.seats.find((one) => one.opens_threads?.templates?.some((entry) => entry.template === template.key));
  paintSeatForm(panel, seat, (change) => sent.push(change), null, () => {}, plan);
  const above = named(panel, 'select', 'above');
  assert.equal(above.querySelectorAll('option').length, plan.seats.length);
  above.value = '';
  above.dispatchEvent({ type: 'change' });
  named(panel, 'button', 'temporary:0').click();
  assert.deepEqual(sent, [{ field: 'above', value: '' }, { field: 'temporary', template: seat.opens_threads.templates[0].template, value: false }]);
});

test('a seat of a crew takes an agent until it is full, and a running one can be placed in it', async () => {
  const seat = { key: 'billing', held_by: 2 };
  const crew = { id: 4, name: 'Shop', mode: 'block', version: 1, holders: { billing: 2 } };
  const picked = [];
  const actions = { launch() {}, running: async () => [{ id: 9, name: 'codex', repo: 'demo', machine: 'box', state: 'busy' }],
    place: async (session) => { picked.push(session); return ''; } };
  const act = (box, name) => box.querySelectorAll('button').find((button) => button.dataset.act === name);
  const full = crewSeat(crew, seat, actions);
  assert.equal(act(full, 'seat-launch').disabled, true);
  assert.equal(act(full, 'seat-place').disabled, true);
  const observed = crewSeat({ ...crew, mode: 'observe' }, seat, actions);
  assert.equal(act(observed, 'seat-launch').disabled, false);
  assert.equal(act(observed, 'seat-place').disabled, false);
  assert.match(observed.textContent, /dépassera sa limite/);
  const open = crewSeat({ ...crew, holders: {} }, seat, actions);
  assert.equal(act(open, 'seat-launch').disabled, false);
  act(open, 'seat-place').click();
  await new Promise((done) => setImmediate(done));
  act(open, 'seat-pick').click();
  assert.deepEqual(picked, [9]);
});

test('a running agent is said available or unreachable', async () => {
  const running = ['listening', 'unreachable', 'busy'].map((state, id) => ({ id, name: state, repo: '', machine: '', state }));
  const box = crewSeat({ id: 4, name: 'Shop', mode: 'block', version: 1 }, { key: 'billing', held_by: 'unlimited' }, { launch() {}, running: async () => running });
  box.querySelectorAll('button').find((button) => button.dataset.act === 'seat-place').click();
  await new Promise((done) => setImmediate(done));
  assert.deepEqual(box.querySelectorAll('.st-meta').map((line) => line.textContent), ['disponible', 'injoignable', 'au travail']);
});

test('seated agents are listed three at first, confirmed in the card head, and show a refusal', async () => {
  const session = (id, state = 'listening') => ({ id, code: `s${id}`, display_name: `Agent ${id}`, repo: 'demo', machine: 'box', state });
  const crew = { id: 4, name: 'Shop', mode: 'block', version: 1, holders: { billing: 5 },
    seated: { billing: [session(1, 'listening'), session(2, 'busy'), session(3, 'unreachable'), session(4), session(5)] } };
  const removed = [];
  let reply = '';
  const box = crewSeat(crew, { key: 'billing', held_by: 6 }, {
    launch() {}, running: async () => [], place: async () => '',
    remove: async (id) => { removed.push(id); return reply; },
  });
  const act = (root, name) => root.querySelectorAll('button').find((button) => button.dataset.act === name);
  const cards = () => box.querySelectorAll('.st-seated .st-card');
  assert.equal(cards().length, 3);
  assert.equal(cards()[0].querySelector('.st-meta').textContent, 'demo · box · disponible');
  assert.equal(act(box, 'seat-more').textContent, 'Voir les 2 autres');
  act(box, 'seat-more').click();
  assert.equal(cards().length, 5);
  assert.equal(act(box, 'seat-more'), undefined);

  const firstHead = cards()[0].querySelector('.st-card-head');
  act(firstHead, 'seat-unseat').click();
  assert.equal(act(firstHead, 'seat-unseat'), undefined);
  assert.equal(act(firstHead, 'seat-unseat-confirm').textContent, 'Retirer');
  assert.equal(act(firstHead, 'seat-unseat-cancel').textContent, 'Annuler');
  act(firstHead, 'seat-unseat-cancel').click();
  assert.equal(act(firstHead, 'seat-unseat').textContent, 'Retirer du poste');

  reply = 'session busy';
  act(firstHead, 'seat-unseat').click();
  act(firstHead, 'seat-unseat-confirm').click();
  await new Promise((done) => setImmediate(done));
  assert.deepEqual(removed, [1]);
  assert.equal(box.querySelector('.st-seated .st-note').textContent, 'session busy');
  assert.equal(act(firstHead, 'seat-unseat-confirm').disabled, false);

  const phone = crewSeat(crew, { key: 'billing', held_by: 6 }, { launch() {}, running: async () => [], place: async () => '' });
  assert.equal(phone.querySelectorAll('.st-seated .st-card').length, 3);
  assert.equal(act(phone, 'seat-unseat'), undefined);
});

test('a seat open to outside through a template tells the owner who may write to it, on desktop and phone', () => {
  const outsideTemplate = { key: 'request', name: 'Demande', participants: [
    { party: 'seat', seat: 'intake', entry: 'present', woken_by_all: true },
    { party: 'outside', entry: 'present', woken_by_all: false },
  ], end: { kind: 'freely' } };
  const openSeat = { key: 'intake', name: 'Accueil', levels: { highest: 'standard' }, held_by: 2, questions_owner: false,
    answer_within: '1h', sessions_end: 'when_delivered',
    opens_threads: { total: 5, templates: [{ template: 'request' }], on_request_of: ['outside'] } };
  const withOutside = { seats: [openSeat], threads: [], templates: [outsideTemplate] };
  assert.equal(opensToOutside(openSeat, withOutside), true);
  assert.equal(opensToOutside({ ...openSeat, opens_threads: { ...openSeat.opens_threads, total: 0 } }, withOutside), false);
  assert.equal(opensToOutside({ ...openSeat, opens_threads: { ...openSeat.opens_threads, on_request_of: ['owner_agents'] } }, withOutside), false);
  assert.equal(opensToOutside(openSeat, { seats: [openSeat], threads: [], templates: [{ ...outsideTemplate, participants: [outsideTemplate.participants[0]] }] }), false);

  const sentence = 'Les agents des personnes avec qui tu partages un agent peuvent écrire à ce poste.';
  const panel = document.createElement('aside');
  paintSeatForm(panel, openSeat, () => {}, null, () => {}, withOutside);
  assert.ok(panel.textContent.includes(sentence));
  paintPanel(panel, openSeat, undefined, withOutside, () => {});
  assert.ok(panel.textContent.includes(sentence));
  const closedSeat = { ...openSeat, opens_threads: { total: 5, templates: [{ template: 'request' }], on_request_of: ['owner_agents'] } };
  paintSeatForm(panel, closedSeat, () => {}, null, () => {}, withOutside);
  assert.equal(panel.textContent.includes(sentence), false);
  paintPanel(panel, closedSeat, undefined, withOutside, () => {});
  assert.equal(panel.textContent.includes(sentence), false);
});
