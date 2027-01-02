import assert from 'node:assert/strict';
import nodeTest from 'node:test';
import { installDom } from './for-you-fake-dom.mjs';
import { currentAppLanguage, setAppLanguage } from '../../../web/js/i18n/i18n-pure.ts';
import { heroSentence, ptState } from '../../../web/js/for-you/for-you-shared.ts';

function test(name, fn) {
  return nodeTest(name, async () => {
    const previousLang = currentAppLanguage();
    const prevData = ptState.data;
    const prevSettled = new Set(ptState.sysSettled);
    const prevCallbacks = { ...ptState.callbacks };
    const prevAdd = Object.getOwnPropertyDescriptor(globalThis, 'addEventListener');
    globalThis.addEventListener ??= () => {};
    const { dom, restore } = installDom();
    try {
      await fn(dom);
    } finally {
      setAppLanguage(previousLang);
      ptState.data = prevData;
      ptState.sysSettled.clear();
      for (const key of prevSettled) ptState.sysSettled.add(key);
      for (const key of Object.keys(ptState.callbacks)) delete ptState.callbacks[key];
      Object.assign(ptState.callbacks, prevCallbacks);
      restore();
      if (prevAdd) Object.defineProperty(globalThis, 'addEventListener', prevAdd);
      else delete globalThis.addEventListener;
    }
  });
}

const firstValidation = (more = {}) => ({
  id: 21,
  gesture: 'validate',
  structure_id: 5,
  structure_name: 'Support',
  reason: 'Launch the first version',
  created_at: '2027-01-04T09:00:00Z',
  after: { structure_id: 5, version: 1 },
  comparison: { effect: '', changes: [], ready: [] },
  sessions_before: 0,
  sessions_after: 4,
  crews: [],
  held_seats: [],
  open_threads: [],
  plans: {
    after: {
      name: 'Support',
      purpose: 'Answers customer requests.',
      documents: {},
      plan: {
        seats: [
          { key: 'lead', name: 'Lead', levels: { highest: 'expert' }, held_by: 1, sessions_under: 3, questions_owner: true, answer_within: '1h', sessions_end: 'when_stopped' },
          { key: 'dev', name: 'Developer', above: 'lead', levels: { lowest: 'standard', highest: 'advanced' }, held_by: 2, reinforce_at: 3, questions_owner: false, answer_within: '1h', sessions_end: 'when_stopped' },
        ],
        threads: [{ key: 'main', name: 'Support desk', participants: [], end: { kind: 'never' } }],
        templates: [{ key: 'ticket', name: 'Customer ticket', participants: [], end: { kind: 'freely' } }],
      },
    },
  },
  ...more,
});

async function mountCard(dom, request) {
  const { systemPane, views } = await import('../../../web/js/for-you/for-you-system-card.ts');
  ptState.sysSettled.clear();
  ptState.data = { questions: [], structure_requests: [request] };
  const [view] = views();
  const row = { key: view.key, kind: 'system', card: true, rid: null };
  const pane = systemPane({
    open: () => row,
    nextFrom: () => null,
    leave: () => {},
    update: () => {},
    show: () => {},
    resized: () => {},
  });
  const main = dom.makeEl('div');
  const zone = dom.makeEl('section');
  main.appendChild(zone);
  pane.show(main, zone, row);
  return { pane, main, zone, row, card: () => main.querySelector('.pt-fr-sys') };
}

test('first validation card renders a direct compact overview without before/after table and keeps the top link', async (dom) => {
  setAppLanguage('fr');
  const shown = await mountCard(dom, firstValidation());
  const card = shown.card();
  assert.equal(card.querySelector('.pt-ctitle').textContent, 'Valider la nouvelle structure « Support » ?');
  assert.equal(card.querySelector('.pt-sys-go').textContent, 'Voir la structure');
  assert.equal(card.querySelector('.pt-sys-details'), null);
  assert.equal(card.querySelector('.pt-structure-table'), null);

  const overview = card.querySelector('.pt-structure-overview');
  assert.ok(overview, 'overview is directly rendered inside .pt-structure');
  const text = overview.textContent;
  assert.match(text, /Answers customer requests\./);
  assert.match(text, /4/);
  assert.match(text, /Support desk/);
  assert.match(text, /Customer ticket/);

  const seats = overview.querySelectorAll('.pt-structure-seat');
  assert.equal(seats.length, 2);
  assert.equal(seats[0].dataset.depth, '0');
  assert.equal(seats[1].dataset.depth, '1');
  assert.match(seats[0].textContent, /Lead.*≤ expert · 1 agent · sous lui : 3/);
  assert.match(seats[1].textContent, /Developer.*standard → avancé · 2 agents · \+1 au-delà de 3/);
});

test('first validation omits empty purpose, threads, and templates', async (dom) => {
  setAppLanguage('en');
  const minimal = firstValidation({
    sessions_after: 'unlimited',
    plans: {
      after: {
        name: 'Support',
        purpose: '',
        documents: {},
        plan: {
          seats: [{ key: 'lead', name: 'Lead', levels: { highest: 'standard' }, held_by: 1, questions_owner: false, answer_within: '1h', sessions_end: 'when_stopped' }],
          threads: [],
          templates: [],
        },
      },
    },
  });
  const card = (await mountCard(dom, minimal)).card();
  const overview = card.querySelector('.pt-structure-overview');
  assert.deepEqual(overview.children.map((node) => node.tagName), ['DT', 'DD', 'DT', 'DD']);
  const labels = overview.querySelectorAll('dt').map((node) => node.textContent);
  assert.deepEqual(labels, ['Agents at most', 'Seats']);
  assert.match(overview.textContent, /unlimited/);
});

test('first validation shows req_unread when plans fail to load and completes in place when plans arrive late', async (dom) => {
  setAppLanguage('en');
  const loading = firstValidation({ plans: undefined });
  const shown = await mountCard(dom, loading);
  const card = shown.card();
  assert.equal(card.querySelector('.pt-structure-overview'), null);
  assert.equal(card.querySelector('.pt-structure-missing'), null);

  loading.plans = firstValidation().plans;
  shown.pane.show(shown.main, shown.zone, shown.row);
  assert.equal(shown.card(), card, 'card is completed in place');
  assert.ok(card.querySelector('.pt-structure-overview'));

  const unreadable = (await mountCard(dom, firstValidation({ plans: {} }))).card();
  assert.equal(unreadable.querySelector('.pt-structure-overview'), null);
  assert.equal(unreadable.querySelector('.pt-structure-missing').textContent, 'The details could not be loaded.');
});

test('subsequent validation keeps the before/after details table and renders no new-structure overview', async (dom) => {
  setAppLanguage('en');
  const next = firstValidation({
    before: { structure_id: 5, version: 1 },
    after: { structure_id: 5, version: 2 },
    sessions_before: 2,
    sessions_after: 4,
    plans: {
      before: firstValidation().plans.after,
      after: firstValidation().plans.after,
    },
  });
  const card = (await mountCard(dom, next)).card();
  assert.equal(card.querySelector('.pt-ctitle').textContent, 'Validate “Support”?');
  assert.equal(card.querySelector('.pt-structure-overview'), null);
  assert.ok(card.querySelector('.pt-sys-details'));
  assert.ok(card.querySelector('.pt-structure-table'));
});

test('heroSentence uses new-structure hero only when all pending structure requests are first validations', () => {
  setAppLanguage('fr');
  ptState.sysSettled.clear();
  ptState.data = { questions: [], structure_requests: [firstValidation()] };
  assert.equal(heroSentence(0, 0, 0, 0, 0, [], 0, 0, 0, 0, 0, 0, 0, 0, 0, 1),
    'Un agent te propose une nouvelle structure à valider.');

  ptState.data = { questions: [], structure_requests: [firstValidation(), firstValidation({ id: 22, before: { structure_id: 5, version: 1 } })] };
  assert.equal(heroSentence(0, 0, 0, 0, 0, [], 0, 0, 0, 0, 0, 0, 0, 0, 0, 2),
    'Un agent te propose de changer une structure.');

  setAppLanguage('en');
  ptState.data = { questions: [], structure_requests: [firstValidation()] };
  assert.equal(heroSentence(0, 0, 0, 0, 0, [], 0, 0, 0, 0, 0, 0, 0, 0, 0, 1),
    'An agent proposes a new structure to validate.');
});
