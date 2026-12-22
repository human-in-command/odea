/*
 * Odea — front-typecheck-config.test.mjs: guards the zero-bundler JSDoc typecheck itself.
 * The type contracts live in tests/front/types/, never in web/; the checked modules opt in
 * with `// @ts-check` so the rest of the plain ES modules stay untyped until migrated.
 * The two configurations select modules by pattern, never by a hand-kept list: this file reads
 * those patterns and checks that together they cover every web/js module exactly once.
 */

import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, existsSync, readdirSync, statSync } from 'node:fs';
import { dirname, join, relative, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const ROOT = fileURLToPath(new URL('../../', import.meta.url));
const TSCONFIG = join(ROOT, 'tests', 'front', 'tsconfig.check.json');
const SCREENS_TSCONFIG = join(ROOT, 'tests', 'front', 'tsconfig.screens.json');
const WEB = join(ROOT, 'web');
const WEB_JS = join(WEB, 'js');

function readJson(file) {
  return JSON.parse(readFileSync(file, 'utf8'));
}

// Every file under a directory tree, as absolute paths.
function filesUnder(dir) {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    return statSync(path).isDirectory() ? filesUnder(path) : [path];
  });
}

// Resolves a `<dir>/**/*<suffix>` pattern, written relative to a config file, to the web/js
// modules it selects. Only that shape is accepted: anything else is a configuration this test
// does not understand, and it fails rather than guess.
function modulesSelectedBy(configPath, pattern) {
  const shape = pattern.match(/^(.*)\/\*\*\/\*([^*/]+)$/);
  assert.ok(shape, `unsupported typecheck pattern ${pattern}: expected <dir>/**/*<suffix>`);
  const [, dir, suffix] = shape;
  assert.equal(resolve(dirname(configPath), dir), WEB_JS, `pattern ${pattern} must select under web/js`);
  return filesUnder(WEB_JS).filter((file) => file.endsWith(suffix));
}

test('tsconfig.check.json is valid JSON with a no-emit, JS-checking setup', () => {
  const config = readJson(TSCONFIG);
  assert.equal(config.compilerOptions.noEmit, true);
  assert.equal(config.compilerOptions.allowJs, true);
  assert.equal(config.compilerOptions.checkJs, false);
  assert.ok(Array.isArray(config.include) && config.include.length === 1);
});

test('every file listed in tsconfig.check.json exists on disk', () => {
  const config = readJson(TSCONFIG);
  for (const file of config.files) {
    assert.ok(existsSync(join(dirname(TSCONFIG), file)), `${file} listed in tsconfig.check.json is missing`);
  }
});

test('the two typecheck configurations cover every web/js module exactly once', () => {
  const check = readJson(TSCONFIG);
  const screens = readJson(SCREENS_TSCONFIG);
  const pure = modulesSelectedBy(TSCONFIG, check.include[0]);
  const display = modulesSelectedBy(SCREENS_TSCONFIG, screens.include[0]);
  const excluded = new Set(modulesSelectedBy(SCREENS_TSCONFIG, screens.exclude[0]));
  const screensChecked = display.filter((file) => !excluded.has(file));
  const overlap = pure.filter((file) => screensChecked.includes(file));
  assert.deepEqual(overlap, [], `modules checked by both configurations: ${overlap.map((f) => relative(ROOT, f)).join(', ')}`);
  const covered = new Set([...pure, ...screensChecked]);
  const everyModule = filesUnder(WEB_JS).filter((file) => file.endsWith('.js'));
  const uncovered = everyModule.filter((file) => !covered.has(file));
  assert.deepEqual(uncovered, [], `web/js modules no typecheck configuration covers: ${uncovered.map((f) => relative(ROOT, f)).join(', ')}`);
  assert.equal(covered.size, everyModule.length);
});

test('every JS file matched by tsconfig.check.json opts in with // @ts-check', () => {
  const check = readJson(TSCONFIG);
  for (const file of modulesSelectedBy(TSCONFIG, check.include[0])) {
    const head = readFileSync(file, 'utf8').split('\n').slice(0, 25).join('\n');
    assert.ok(head.includes('// @ts-check'), `${relative(ROOT, file)} must carry // @ts-check near its top`);
  }
});

test('web/ holds no package.json, node_modules, nor .d.ts files', () => {
  const files = filesUnder(WEB);
  for (const path of files) {
    assert.ok(!path.endsWith('/package.json') && !path.endsWith('package.json'), `no package.json in web/: ${path}`);
    assert.ok(!path.includes(`${join(WEB, 'node_modules')}/`), `no node_modules in web/: ${path}`);
    assert.ok(!path.endsWith('.d.ts'), `no .d.ts in web/: ${path}`);
  }
});
