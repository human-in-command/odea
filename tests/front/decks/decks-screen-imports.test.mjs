// Guards against silent fallback to browser global localStorage (object, not
// callable) if a cut B5 module forgets to import it from decks-screen-shared.js.
import assert from 'node:assert/strict';
import test from 'node:test';
import { DECK_SCREEN_MODULES, moduleSource } from './decks-screen-source.mjs';

const escapeRe = (s) => s.replace(/[\\^$.*+?()[\]{}|]/g, '\\$&');
const strip = (s) => s.replace(/\/\*[\s\S]*?\*\//g, '').replace(/(^|[^:'"`])\/\/[^\n]*/g, '$1');
const exportsOf = (src) => new Set([...strip(src).matchAll(/export\s+(?:async\s+)?(?:function\*?|const|let|class)\s+([\w$]+)/g)].map((m) => m[1])
  .concat([...strip(src).matchAll(/export\s*\{([^}]*)\}/g)].flatMap((m) => m[1].split(',').map((x) => x.trim().split(/\s+as\s+/).pop()).filter(Boolean))));
const importedNames = (src) => new Set([...strip(src).matchAll(/import\s*\{([^}]*)\}\s*from/g)]
  .flatMap((m) => m[1].split(',').map((x) => x.trim().split(/\s+as\s+/).pop()).filter(Boolean)));

const HELPERS = new Set([...exportsOf(moduleSource('decks-screen-shared.js'))]);

test('helpers of decks-screen-shared.js are imported wherever they are called', () => {
  assert.ok(HELPERS.has('localStorage'), 'the scan knows the localStorage helper');
  const modules = [...DECK_SCREEN_MODULES, 'decks-screen-dialogs.js', 'decks-screen-mobile.js',
    'decks-screen-upload.js', 'decks-screen-card-passages.js'];
  for (const m of new Set(modules)) {
    const src = strip(moduleSource(m));
    const imported = importedNames(src);
    for (const name of HELPERS) {
      const called = new RegExp(`(?<![\\w$.])${escapeRe(name)}\\s*\\(`).test(src);
      if (!called) continue;
      const declared = new RegExp(`(?:function\\s+|const\\s+|let\\s+)${escapeRe(name)}\\b`).test(src);
      assert.ok(imported.has(name) || declared, `${m} calls ${name}() but neither imports nor declares it`);
    }
  }
});
