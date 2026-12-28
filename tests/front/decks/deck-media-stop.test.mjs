import test from 'node:test';
import assert from 'node:assert/strict';
import './fake-dom.mjs';

globalThis.window ??= globalThis;
globalThis.matchMedia ??= () => ({ matches: false, addEventListener() {}, removeEventListener() {} });
globalThis.addEventListener ??= () => {};
globalThis.removeEventListener ??= () => {};

test('cutLesMedia pauses every audio and video element inside hostName', async () => {
  const paused = [];
  const makeMedia = (id) => ({ pause() { paused.push(id); } });
  const hostName = {
    querySelectorAll(selector) {
      if (selector === 'video') return [makeMedia('v1'), makeMedia('v2')];
      if (selector === 'audio') return [makeMedia('a1'), makeMedia('a2')];
      return [];
    },
  };
  const { cutLesMedia } = await import('../../../web/js/attachments/attachments-media.js');
  cutLesMedia(/** @type {any} */ (hostName));
  assert.deepEqual(paused, ['v1', 'v2', 'a1', 'a2']);
});

test('startWorkSession demonter() pauses audio and video elements in hostName', async () => {
  const paused = [];
  const makeMedia = (id) => ({ pause() { paused.push(id); } });
  const hostName = {
    querySelectorAll(selector) {
      if (selector === 'video') return [makeMedia('deck-v1')];
      if (selector === 'audio') return [makeMedia('deck-a1')];
      return [];
    },
    remove() {},
  };
  const { startWorkSession } = await import('../../../web/js/decks/decks-screen-work.ts');
  const session = startWorkSession(
    /** @type {any} */ (hostName),
    /** @type {any} */ ({ unmounted: false, doc: null }),
    null,
    /** @type {any} */ ({
      setMode() {},
      placeTray() {},
      resize() {},
      updateHelp() {},
      setBanner() {},
      read() { return Promise.resolve(false); },
      updateNext() {},
      takeKey() {},
      onBackGesture() {},
      stopUpload() {},
      destroyTop() {},
      destroySheet() {},
      closeWindow() {},
      closeBlockModal() {},
      closeLeave() {},
      stopCardPassages() {},
    }),
  );
  session.demonter();
  assert.deepEqual(paused, ['deck-v1', 'deck-a1']);
});
