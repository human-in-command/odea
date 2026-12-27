import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const rootDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '../../..');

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
  const { cutLesMedia } = await import(path.join(rootDir, 'web/js/attachments/attachments-media.js'));
  cutLesMedia(/** @type {any} */ (hostName));
  assert.deepEqual(paused, ['v1', 'v2', 'a1', 'a2']);
});

test('decks-screen-work calls cutLesMedia(hostName) on unmount', () => {
  const src = fs.readFileSync(path.join(rootDir, 'web/js/decks/decks-screen-work.js'), 'utf8');
  assert.match(src, /import\s+\{\s*cutLesMedia\s*\}\s+from\s+'\.\.\/attachments\/attachments-media\.js'/);
  const demonterMatch = src.match(/demonter\(\)\s*\{[\s\S]*?\n\s*\},/);
  assert.ok(demonterMatch, 'demonter() should exist in decks-screen-work.js');
  assert.match(demonterMatch[0], /cutLesMedia\(hostName\)/);
});

test('app.js calls cutLesMedia(appEl) on odea:navigation and popstate', () => {
  const src = fs.readFileSync(path.join(rootDir, 'web/js/app.js'), 'utf8');
  assert.match(src, /import\s+\{\s*cutLesMedia\s*\}\s+from\s+'\.\/attachments\/attachments-media\.js'/);
  assert.match(src, /addEventListener\('odea:navigation',\s*\(\)\s*=>\s*\{\s*cutLesMedia\(appEl\)/);
  assert.match(src, /addEventListener\('popstate',\s*\(\)\s*=>\s*\{\s*cutLesMedia\(appEl\)/);
});
