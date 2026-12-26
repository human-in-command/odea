import assert from 'node:assert/strict';
import test from 'node:test';

import { installFakeDom } from './network-test-helpers.mjs';

const STATIC = new URL('../../../web/', import.meta.url).href;

test('periodic timeline refresh does not reset cursor, trace, note, or play button during Forest playback', async (t) => {
  const env = installFakeDom();
  const HOUR = 36e5;
  const baseNow = Date.UTC(2026, 11, 26, 12, 0, 0);
  let perfNow = 1000;
  const origPerf = Object.getOwnPropertyDescriptor(globalThis, 'performance');
  Object.defineProperty(globalThis, 'performance', { value: { now: () => perfNow }, configurable: true });
  t.mock.timers.enable({ apis: ['Date'], now: baseNow });

  try {
    const dom = env.mountNetworkDom();
    const { setAppLanguage } = await import(STATIC + 'js/i18n/i18n-pure.js');
    const { selectRendered } = await import(STATIC + 'js/network/network-renders.js');
    const { createTimeline, renderTimeline, replayCut } = await import(STATIC + 'js/network/network-timeline.js');
    const { bindTime, followBar, lookedAt, barMoved } = await import(STATIC + 'js/network/network-forest-time.js');
    const { replaySlice, sinceWindow } = await import(STATIC + 'js/network/network-pure.js');
    setAppLanguage('en');
    selectRendered('forest', { keep: false });

    const makeWindow = (series) => ({
      hours: 24,
      buckets: 24,
      bucket_min: 60,
      since: new Date(baseNow - 24 * HOUR).toISOString(),
      series,
      counts: { listening: 1, busy: 0, silent: 0, humans: 0, threads: 1, messages: 5 },
      humans: [],
      guests: [],
      sessions: [],
      threads: [],
      thresholds: {},
    });

    let currentWindow = makeWindow(Array.from({ length: 24 }, (_, i) => (i === 5 ? 3 : 0)));
    const ctx = {
      filteredWindow: () => currentWindow,
      onReplayChange: () => {},
      isNetworkActive: () => true,
    };

    const frise = createTimeline(ctx);
    dom.grid.appendChild(frise);
    renderTimeline(currentWindow, null, () => '24 h');
    bindTime(() => true);

    // Scrub to the first slice via keyboard Home, then advance 6 steps with ArrowRight.
    const rail = frise.querySelector('.ov-rail');
    for (const fn of rail.listeners.keydown || []) fn({ key: 'Home', preventDefault() {} });
    for (let i = 0; i < 6; i++) {
      for (const fn of rail.listeners.keydown || []) fn({ key: 'ArrowRight', preventDefault() {} });
    }
    assert.equal(replayCut(), 6);

    const frame = () => {
      const now = Date.now();
      const cut = replayCut();
      const slice = cut === null ? null : replaySlice(currentWindow, cut, now);
      const at = lookedAt(now, cut, slice ? slice.finMs : null, sinceWindow(currentWindow, now));
      followBar(now, at);
    };
    frame();

    // Start Forest playback by clicking the play button (.ov-reading).
    const btn = frise.querySelector('.ov-reading');
    for (const fn of env.doc.listeners.click || []) fn({ target: btn, stopImmediatePropagation() {} });
    assert.equal(barMoved(), true);

    // Advance playback so cursor moves past the initially scrubbed slot (6 -> > 29.17%).
    perfNow += 2000;
    frame();

    const cursor = frise.querySelector('.ov-f-cursor');
    const trace = frise.querySelector('.ov-f-trace');
    const note = frise.querySelector('.ov-f-note');
    const playedLeft = cursor.style.left;
    const playedWidth = trace.style.width;
    const playedNoteText = note.textContent;
    const playedNoteLeft = note.style.left;
    assert.ok(parseFloat(playedLeft) > ((6 + 1) / 24) * 100, 'playback moved cursor past scrubbed slot');
    assert.equal(btn.classList.contains('on'), true);

    // Simulate a periodic 20s poll refresh with changed bar series.
    currentWindow = makeWindow(Array.from({ length: 24 }, (_, i) => (i === 5 ? 3 : i === 23 ? 2 : 0)));
    renderTimeline(currentWindow, null, () => '24 h');

    assert.equal(cursor.style.left, playedLeft, 'cursor must not snap back to scrubbed slot');
    assert.equal(trace.style.width, playedWidth, 'trace must not snap back to scrubbed slot');
    assert.equal(note.hidden, false, 'time note must stay visible');
    assert.equal(note.textContent, playedNoteText, 'time note text must not snap back');
    assert.equal(note.style.left, playedNoteLeft, 'time note position must not snap back');
    assert.equal(btn.classList.contains('on'), true, 'play button must stay active');

    // Scrubbing the bar during Forest playback must still move the cursor and clear Forest playback.
    for (const fn of rail.listeners.keydown || []) fn({ key: 'ArrowRight', preventDefault() {} });
    assert.equal(replayCut(), 7);
    assert.equal(barMoved(), false);
    assert.equal(cursor.style.left, `${((7 + 1) / 24) * 100}%`);
    assert.equal(btn.classList.contains('on'), false);

    // Clicking Now returns to live.
    const endBtn = frise.querySelector('.ov-f-end');
    for (const fn of env.doc.listeners.click || []) fn({ target: endBtn, stopImmediatePropagation() {} });
    for (const fn of endBtn.listeners.click || []) fn({});
    assert.equal(replayCut(), null);
    assert.equal(barMoved(), false);
    assert.equal(cursor.style.left, '100%');
    assert.equal(note.hidden, true);
  } finally {
    if (origPerf) Object.defineProperty(globalThis, 'performance', origPerf);
    env.restore();
  }
});
