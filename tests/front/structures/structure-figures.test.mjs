import { test } from 'node:test';
import assert from 'node:assert/strict';
import { installFakeDom } from '../decks/fake-dom.mjs';

if (!globalThis.document) installFakeDom(() => ({ body: {} }));

const { currentAppLanguage, setAppLanguage } = await import('../../../web/js/i18n/i18n-pure.ts');
const {
  figureCards, formatCountDelta, formatDurationDelta, formatFiguresDuration, formatLoadNumber, panelLoadBadge, seatLoadBadge,
} = await import('../../../web/js/structures/structure-figures-pure.ts');
const { loadStructures } = await import('../../../web/js/structures/structures.ts');
const { source } = await import('../../../web/js/structures/structure-source.ts');
await import('./structure-memory.mjs');
const { EXAMPLE } = await import('./structure-example.mjs');

const tick = () => new Promise((done) => setImmediate(done));

const sampleFigures = (days) => ({
  days,
  total: {
    agents: 7,
    waiting_requests: days === 7 ? 10 : 14,
    current: { requests: days === 7 ? 86 : 320, answers: 71, launches: 14, refusals: 2, median_answer_seconds: 2280 },
    previous: { requests: 74, answers: 66, launches: 11, refusals: 3, median_answer_seconds: 2640 },
  },
  seats: [
    { key: 'lead', name: 'Support lead', agents: 1, waiting_requests: 0,
      current: { requests: 12, answers: 12, launches: 1, refusals: 0, median_answer_seconds: 45 },
      previous: { requests: 12, answers: 12, launches: 1, refusals: 0, median_answer_seconds: 45 } },
    { key: 'intake', name: 'Front desk', agents: 2, waiting_requests: 11,
      current: { requests: 41, answers: 33, launches: 6, refusals: 0, median_answer_seconds: 720 },
      previous: { requests: 27, answers: 27, launches: 4, refusals: 0, median_answer_seconds: 480 } },
    { key: 'billing', name: 'Billing', agents: 1, waiting_requests: 2,
      current: { requests: 18, answers: 17, launches: 3, refusals: 1, median_answer_seconds: 6000 },
      previous: { requests: 20, answers: 18, launches: 3, refusals: 1, median_answer_seconds: 7200 } },
    { key: 'quality', name: 'Quality', agents: 0, waiting_requests: 1,
      current: { requests: 5, answers: 3, launches: 1, refusals: 0 },
      previous: { requests: 4, answers: 3, launches: 1, refusals: 0 } },
    { key: 'writing', name: 'Help writing', agents: 2, waiting_requests: 1,
      current: { requests: 10, answers: 6, launches: 3, refusals: 1, median_answer_seconds: 3120 },
      previous: { requests: 8, answers: 2, launches: 2, refusals: 2 } },
  ],
});

test('figure formatting handles decimals, durations, deltas and thresholds in FR and EN', () => {
  const before = currentAppLanguage();
  try {
    setAppLanguage('fr');
    assert.equal(formatLoadNumber(1.4), '1,4');
    assert.equal(formatLoadNumber(2), '2');
    assert.equal(formatLoadNumber(5.5), '5,5');
    assert.equal(formatLoadNumber(0.03), '< 0,1');
    assert.equal(formatFiguresDuration(45), '45 s');
    assert.equal(formatFiguresDuration(2280), '38 min');
    assert.equal(formatFiguresDuration(6000), '1 h 40');
    assert.equal(formatFiguresDuration(7200), '2 h');
    assert.equal(formatFiguresDuration(93600), '1 j 2 h');
    assert.equal(formatCountDelta(86, 74), '+12');
    assert.equal(formatCountDelta(2, 3), '-1');
    assert.equal(formatCountDelta(4, 4), '0');
    assert.equal(formatDurationDelta(2280, 2640), '-6 min');
    assert.equal(formatDurationDelta(720, 480), '+4 min');
    assert.equal(formatDurationDelta(45, 45), '0');
    assert.equal(formatDurationDelta(undefined, 600), '');
    assert.equal(formatDurationDelta(600, undefined), '');

    const { whole, seats } = figureCards(sampleFigures(7), EXAMPLE.structure.plan);
    assert.equal(whole.title, 'Toute la structure');
    assert.deepEqual(whole.badge, { text: '1,4 en attente par agent', strong: false });
    assert.deepEqual(seats[1].badge, { text: '5,5 en attente par agent', strong: true });
    assert.deepEqual(seats[2].badge, { text: '2 en attente par agent', strong: false });
    assert.deepEqual(seats[3].badge, { text: 'personne en poste', strong: true });
    assert.deepEqual(seats[3].rows[2], { id: 'answer_time', label: 'Délai de réponse', value: '< 5 réponses', delta: '' });
    assert.deepEqual(seats[4].rows[2], { id: 'answer_time', label: 'Délai de réponse', value: '52 min', delta: '' });
    assert.equal(seatLoadBadge(sampleFigures(7).seats[0], undefined), null);
    assert.deepEqual(seatLoadBadge(sampleFigures(7).seats[1], 5), { text: '5,5 en attente', strong: true });
    assert.deepEqual(seatLoadBadge(sampleFigures(7).seats[3], undefined), { text: 'personne en poste', strong: true });

    setAppLanguage('en');
    assert.equal(formatLoadNumber(5.5), '5.5');
    assert.deepEqual(panelLoadBadge(sampleFigures(7).seats[1], 5), { text: '5.5 waiting per agent', strong: true });
    assert.deepEqual(panelLoadBadge(sampleFigures(7).seats[3]), { text: 'no one seated', strong: true });
    assert.equal(figureCards(sampleFigures(7), EXAMPLE.structure.plan).seats[3].rows[2].value, '< 5 answers');
  } finally {
    setAppLanguage(before);
  }
});

test('opening Figures loads 7 and 30 days, shows seat load pills, and clears them on close', async () => {
  let view = document.querySelector('#view-structures');
  if (!view) {
    view = document.createElement('section');
    view.id = 'view-structures';
    document.body.appendChild(view);
  }
  const previousFigures = source.figures;
  const wide = globalThis.matchMedia;
  const asked = [];
  try {
    source.figures = async (id, days) => { asked.push([id, days]); return sampleFigures(days); };
    await loadStructures();
    const stage = view.querySelector('.st-stage');
    const panel = view.querySelector('.st-panel');
    if (!stage.clientWidth) {
      Object.assign(stage, { clientWidth: 1600, clientHeight: 900, setPointerCapture() {}, getBoundingClientRect: () => ({ left: 0, top: 0 }) });
      Object.assign(panel, { offsetWidth: 360, offsetHeight: 0 });
      await loadStructures();
    }
    const listButton = (name) => view.querySelectorAll('button').find((button) => button.dataset.list === name);
    const seatBox = (key) => view.querySelectorAll('.st-node').find((box) => box.dataset.node === `seat:${key}`);
    assert.equal(listButton('figures').textContent, 'Chiffres');

    listButton('figures').click();
    await tick();
    assert.deepEqual(asked, [[1, 7]]);
    assert.equal(panel.hidden, false);
    assert.match(panel.textContent, /Chiffres.*7 jours.*30 jours.*Comparé aux 7 jours d’avant/);
    assert.match(panel.textContent, /Toute la structure.*1,4 en attente par agent.*86.*\+12.*38 min.*-6 min/);
    assert.match(panel.textContent, /Quality.*personne en poste.*< 5 réponses/);
    assert.equal(seatBox('lead').querySelector('.st-load'), null);
    assert.equal(seatBox('intake').querySelector('.st-load').textContent, '5,5 en attente');
    assert.ok(seatBox('intake').querySelector('.st-load').classList.contains('st-strong'));
    assert.equal(seatBox('billing').querySelector('.st-load').textContent, '2 en attente');
    assert.equal(seatBox('billing').querySelector('.st-load').classList.contains('st-strong'), false);
    assert.equal(seatBox('quality').querySelector('.st-load').textContent, 'personne en poste');

    panel.querySelectorAll('button').find((button) => button.dataset.field === 'figures_days:1').click();
    await tick();
    assert.deepEqual(asked, [[1, 7], [1, 30]]);
    assert.match(panel.textContent, /Comparé aux 30 jours d’avant/);
    assert.match(panel.textContent, /320/);

    panel.querySelector('.st-close').click();
    assert.equal(panel.hidden, true);
    assert.equal(seatBox('intake').querySelector('.st-load'), null);
    assert.equal(seatBox('quality').querySelector('.st-load'), null);

    globalThis.matchMedia = () => ({ matches: true, addEventListener() {} });
    listButton('figures').click();
    await tick();
    assert.equal(panel.hidden, false);
    assert.match(panel.textContent, /Toute la structure/);
    panel.querySelector('.st-close').click();
  } finally {
    globalThis.matchMedia = wide;
    source.figures = previousFigures;
    view.querySelector('.st-close')?.click();
    await loadStructures();
  }
});
