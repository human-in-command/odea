// Wave 4b Lot 1: route-level dynamic import() keeps heavy secondary screens out of the
// static boot graph of web/js/app.js while preserving zero-bundler literal specifiers and
// architecture.test.mjs size caps.
//
// COMMAND (from repository root):
//   node --test tests/front/front-p2-lazy-routes.test.mjs

import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import path from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

const TEST_DIR = path.dirname(fileURLToPath(import.meta.url));
const REPO_ROOT = path.resolve(TEST_DIR, '..', '..');
const JS_DIR = path.join(REPO_ROOT, 'web', 'js');

function readJs(name) {
  return readFileSync(path.join(JS_DIR, name), 'utf8');
}

function lineCount(content) {
  if (content === '') return 0;
  return content.split(/\r?\n/).length - (content.endsWith('\n') ? 1 : 0);
}

function stripComments(src) {
  return src.replace(/\/\*[\s\S]*?\*\//g, '').replace(/(^|[^:])\/\/.*$/gm, '$1');
}

function resolveImport(fromFile, spec) {
  const base = path.posix.dirname(fromFile);
  return path.posix.normalize(base === '.' ? spec : `${base}/${spec}`);
}

function staticImports(name) {
  const cleaned = stripComments(readJs(name));
  const out = [];
  const patterns = [
    /\bimport\s+(?:[^'";]*?\s+from\s*)?['"](\.\.?\/[^'"]+\.js)['"]/g,
    /\bexport\s+[^'";]*?\bfrom\s*['"](\.\.?\/[^'"]+\.js)['"]/g,
  ];
  for (const re of patterns) {
    let m;
    while ((m = re.exec(cleaned)) !== null) out.push(resolveImport(name, m[1]));
  }
  return [...new Set(out)];
}

function dynamicImports(name) {
  const cleaned = stripComments(readJs(name));
  const out = [];
  const re = /\bimport\s*\(\s*['"](\.\.?\/[^'"]+\.js)['"]\s*\)/g;
  let m;
  while ((m = re.exec(cleaned)) !== null) out.push(resolveImport(name, m[1]));
  return [...new Set(out)];
}

function staticReachable(entry) {
  const seen = new Set();
  const stack = [entry];
  while (stack.length) {
    const cur = stack.pop();
    if (seen.has(cur)) continue;
    seen.add(cur);
    for (const next of staticImports(cur)) {
      if (!seen.has(next)) stack.push(next);
    }
  }
  return seen;
}

const DEFERRED_SCREENS = [
  'network/network.js',
  'network/network-scene.js',
  'network/network-g5-pure.js',
  'network/network-style.js',
  'documents/documents-screen.js',
  'decks/decks-screen.js',
  'decks/decks-screen-shared.js',
  'decks/decks-screen-upload.js',
  'decks/decks-screen-dialogs.js',
  'decks/decks-screen-card-passages.js',
  'decks/decks-screen-grid.js',
  'decks/decks-screen-mobile.js',
  'decks/decks-screen-work.js',
  'decks/decks-margin.js',
  'decks/decks-margin-cards.js',
  'projects/repositories.js',
  'people/people.js',
  'people/people-pure.js',
  'usage/usage.js',
  'usage/usage-top.js',
  'usage/usage-top-pure.js',
  'usage/usage-explore.js',
  'usage/usage-explore-pure.js',
  'usage/usage-explore-chart-pure.js',
  'usage/usage-explore-rhythm.js',
  'usage/usage-explore-sessions.js',
  'sessions/sessions.js',
  'documents/all-documents.js',
  'admin/admin-console.js',
  'admin/admin-console-pure.js',
];

test('heavy secondary screens are absent from the static boot graph of app.js', () => {
  const boot = staticReachable('app.js');
  for (const mod of DEFERRED_SCREENS) {
    assert.equal(boot.has(mod), false, `${mod} must stay deferred off the static boot graph of app.js`);
  }
});

test('app.js and documents.js reference every lazy entry point via literal dynamic import()', () => {
  const appDyn = new Set([...dynamicImports('app.js'), ...dynamicImports('shell/screens.js')]);
  for (const mod of [
    'network/network.js',
    'network/network-scene.js',
    'network/network-pure.js',
    'documents/documents-screen.js',
    'documents/all-documents.js',
    'admin/admin.js',
    'admin/admin-console.js',
    'projects/repositories.js',
    'sessions/sessions.js',
    'usage/usage.js',
    'people/people.js',
  ]) {
    assert.ok(appDyn.has(mod), `app.js/screens.js must lazy-load ./${mod} with a literal dynamic import()`);
  }
  const docsDyn = new Set(dynamicImports('documents/documents.js'));
  assert.ok(docsDyn.has('documents/documents-screen.js'), 'documents.js must lazy-load ./documents/documents-screen.js');
  assert.equal(staticImports('documents/documents.js').includes('documents/documents-screen.js'), false);
  assert.equal(staticImports('threads/thread-list.js').includes('network/network.js'), false);
});

test('modified entry modules respect frozen size caps from architecture.test.mjs', () => {
  assert.ok(lineCount(readJs('app.js')) <= 1164, `app.js exceeded 1164 lines (${lineCount(readJs('app.js'))})`);
  assert.ok(lineCount(readJs('threads/thread-list.js')) <= 600, `thread-list.js exceeded 600 lines (${lineCount(readJs('threads/thread-list.js'))})`);
  assert.ok(lineCount(readJs('documents/documents.js')) <= 839, `documents.js exceeded 839 lines (${lineCount(readJs('documents/documents.js'))})`);
});
