// The time shown over the cursor during a replay (network-timeline.js): the time alone, where the
// cursor stands; what the replay shows is said on hover.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { installFakeDom } from './network-test-helpers.mjs';

test('a replay shows the time alone, over the cursor, and says the rest on hover', async () => {
  const { restore } = installFakeDom();
  try {
    const T = await import('../../../web/js/network/network-timeline.js');
    const since = new Date(Date.now() - 24 * 3600000).toISOString();
    const w = { since, buckets: 48, bucket_min: 30, threads: [], series: [] };
    T.setCityTexts(true);
    const bar = T.createTimeline({ filteredWindow: () => w, onReplayChange: () => {}, isNetworkActive: () => true });
    const all = (el) => [el, ...[...(el.children || [])].flatMap(all)];
    const one = (name) => all(bar).find((el) => el.classList?.contains(name));
    const note = one('ov-f-note'), rail = one('ov-rail');
    assert.equal(note.hidden, true, 'live, nothing is said');
    assert.ok(all(rail).includes(note), 'it moves along the rail');
    rail.dispatchEvent({ type: 'keydown', key: 'Home', preventDefault() {} });
    assert.equal(T.replayCut(), 0);
    assert.equal(note.hidden, false);
    assert.match(note.textContent, /^\d{2}:\d{2}( [AP]M)? – \d{2}:\d{2}( [AP]M)?$/);
    assert.equal(note.style.left, one('ov-f-cursor').style.left);
    assert.ok(note.title.length > 20 && !note.textContent.includes(note.title));
    T.resetReplay();
  } finally { restore?.(); }
});
