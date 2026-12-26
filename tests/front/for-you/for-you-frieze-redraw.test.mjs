import test from 'node:test';
import assert from 'node:assert/strict';
import { installDom } from './for-you-fake-dom.mjs';

const { dom } = installDom();
const handlers = {};
const wide = (q = '') => ({ matches: !String(q).includes('reduced'), addEventListener() {}, removeEventListener() {} });
globalThis.window.matchMedia = wide;
globalThis.matchMedia = wide;
globalThis.window.addEventListener = (type, fn) => { (handlers[type] ||= []).push(fn); };
globalThis.addEventListener ??= () => {};
globalThis.Element ??= globalThis.Node;
globalThis.document.documentElement = { clientWidth: 1440 };
globalThis.window.innerHeight = 900;
globalThis.fetch = async () => new Response('{"items":[],"entries":[]}', { status: 200, headers: { 'Content-Type': 'application/json' } });

const { ptState } = await import('../../../web/js/for-you/for-you-shared.js');
const { ptQuestion } = await import('../../../web/js/for-you/for-you-questions.js');
const { mountFrieze, forgetFrieze, openRow, move } = await import('../../../web/js/for-you/for-you-frieze.js');
ptState.callbacks.ptQuestion = ptQuestion;

function makeMount() {
  const view = dom.makeEl('div');
  view.id = 'view-pourtoi';
  view.className = 'on';
  const layout = dom.makeEl('div');
  layout.dataset = {};
  const main = dom.makeEl('div');
  main.className = 'pt-main';
  const hero = dom.makeEl('div');
  hero.className = 'pt-hero';
  const pos = dom.makeEl('span');
  pos.className = 'p2-queue-pos';
  const slot = dom.makeEl('span');
  slot.className = 'p2-hist-slot';
  hero.append(pos, slot);
  const zone = dom.makeEl('section');
  zone.className = 'pt-stack';
  main.append(hero, zone);
  layout.appendChild(main);
  view.appendChild(layout);
  globalThis.document.querySelector = (s) => (s === '#view-pourtoi' ? view : s.startsWith('#view-pourtoi ') ? view.querySelector(s.slice('#view-pourtoi '.length)) : null);
  globalThis.document.querySelectorAll = (s) => (s.startsWith('#view-pourtoi ') ? view.querySelectorAll(s.slice('#view-pourtoi '.length)) : []);
  return { view, layout, main, zone, pos, slot };
}

test('Piste 2 carousel mounts stage, up to 3 depth peeks, and switches to history when empty', () => {
  try {
    const { layout, main, zone, pos } = makeMount();
    const q = (id) => ({ request_id: id, thread_id: 1, thread_subject: `Fil ${id}`, author_handle: 'a@b', content: `Question ${id}?`, created_at: `2026-12-25T10:0${id}:00Z` });
    ptState.data = { questions: [1, 2, 3, 4].map(q), decks: [] };
    ptState.order = [4, 3, 2, 1];
    mountFrieze(layout, true);
    assert.ok(layout.classList.contains('pt-p2'), 'mounts .pt-p2 layout');
    const stage = main.querySelector('.p2-carousel-stage');
    assert.ok(stage && main.querySelector('.p2-history-panel'), 'mounts stage and history panel');
    assert.equal(stage.querySelectorAll('.p2-peek').length, 3, 'renders 3 depth peeks behind active card');
    assert.equal(pos.textContent, '1 / 4');
    assert.equal(main.querySelector('.p2-history-panel').hidden, true);
    move(1);
    assert.equal(pos.textContent, '2 / 4', 'step forward updates carousel position');
    openRow('q4');
    assert.equal(pos.textContent, '4 / 4', 'clicking peek / openRow selects target card');
    forgetFrieze();

    ptState.data = { questions: [], decks: [] };
    ptState.order = [];
    mountFrieze(layout, true);
    const emptyStage = main.querySelector('.p2-carousel-stage');
    assert.equal(emptyStage.hidden, true, 'empty queue hides empty stage');
    assert.equal(main.querySelector('.p2-history-panel').hidden, false, 'empty queue shows history panel directly');
    assert.ok(zone);
  } finally {
    forgetFrieze();
    ptState.data = null;
  }
});

test('board-read and card-grew listeners remain registered for Piste 2 cards', () => {
  assert.ok(Array.isArray(handlers['pt-boards-read']) && handlers['pt-boards-read'].length > 0);
  assert.ok(Array.isArray(handlers['pt-card-grew']) && handlers['pt-card-grew'].length > 0);
});

test('ptQuestion hides stakes === "none" in For You while preserving it in threads', () => {
  const q = { request_id: 99, thread_id: 1, content: 'Question?', stakes: 'none', created_at: '2026-12-25T10:00:00Z' };
  assert.equal(ptQuestion(q).querySelector('.pt-stakes'), null);
  assert.ok(ptQuestion(q, { inThread: true }).querySelector('.pt-stakes'));
});
