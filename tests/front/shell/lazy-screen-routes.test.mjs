
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import path from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

const TEST_DIR = path.dirname(fileURLToPath(import.meta.url));
const REPO_ROOT = path.resolve(TEST_DIR, '..', '..', '..');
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
    /\bimport\s+(?!type\s)(?:[^'";]*?\s+from\s*)?['"](\.\.?\/[^'"]+\.(?:js|ts))['"]/g,
    /\bexport\s+(?!type\s)[^'";]*?\bfrom\s*['"](\.\.?\/[^'"]+\.(?:js|ts))['"]/g,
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
  const re = /\bimport\s*\(\s*['"](\.\.?\/[^'"]+\.(?:js|ts))['"]\s*\)/g;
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
  'network/network-g5-pure.ts',
  'network/network-style.js',
  'documents/documents-screen.ts',
  'decks/decks-screen.ts',
  'decks/decks-screen-shared.ts',
  'decks/decks-screen-upload.ts',
  'decks/decks-screen-dialogs.ts',
  'decks/decks-screen-card-passages.ts',
  'decks/decks-screen-mobile.ts',
  'decks/decks-screen-work.ts',
  'projects/repositories.ts',
  'people/people.ts',
  'people/people-pure.ts',
  'usage/usage.ts',
  'usage/usage-top.ts',
  'usage/usage-top-pure.ts',
  'usage/usage-explore.ts',
  'usage/usage-explore-pure.ts',
  'usage/usage-explore-chart-pure.ts',
  'usage/usage-explore-rhythm.ts',
  'usage/usage-explore-sessions.ts',
  'sessions/sessions.ts',
  'documents/all-documents.ts',
  'admin/admin-console.ts',
  'admin/admin-console-pure.ts',
];

test('heavy secondary screens are absent from the static boot graph of app.ts', () => {
  const boot = staticReachable('app.ts');
  for (const mod of DEFERRED_SCREENS) {
    assert.equal(boot.has(mod), false, `${mod} must stay deferred off the static boot graph of app.ts`);
  }
});

test('app.ts and documents.ts reference every lazy entry point via literal dynamic import()', () => {
  const appDyn = new Set([...dynamicImports('app.ts'), ...dynamicImports('shell/screens.ts')]);
  for (const mod of [
    'network/network.js',
    'network/network-scene.js',
    'network/network-pure.js',
    'documents/documents-screen.ts',
    'documents/all-documents.ts',
    'admin/admin.ts',
    'admin/admin-console.ts',
    'projects/repositories.ts',
    'sessions/sessions.ts',
    'usage/usage.ts',
    'people/people.ts',
  ]) {
    assert.ok(appDyn.has(mod), `app.ts/screens.ts must lazy-load ./${mod} with a literal dynamic import()`);
  }
  const docsDyn = new Set(dynamicImports('documents/documents.ts'));
  assert.ok(docsDyn.has('documents/documents-screen.ts'), 'documents.ts must lazy-load ./documents/documents-screen.ts');
  assert.equal(staticImports('documents/documents.ts').includes('documents/documents-screen.ts'), false);
  assert.equal(staticImports('threads/thread-list.ts').includes('network/network.js'), false);
});

test('modified entry modules respect frozen size caps from architecture.test.mjs', () => {
  assert.ok(lineCount(readJs('app.ts')) <= 1164, `app.ts exceeded 1164 lines (${lineCount(readJs('app.ts'))})`);
  assert.ok(lineCount(readJs('threads/thread-list.ts')) <= 600, `thread-list.js exceeded 600 lines (${lineCount(readJs('threads/thread-list.ts'))})`);
  assert.ok(lineCount(readJs('documents/documents.ts')) <= 839, `documents.ts exceeded 839 lines (${lineCount(readJs('documents/documents.ts'))})`);
});
