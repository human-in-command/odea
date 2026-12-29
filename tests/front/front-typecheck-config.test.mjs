
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, existsSync, readdirSync, statSync } from 'node:fs';
import { dirname, join, relative, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const ROOT = fileURLToPath(new URL('../../', import.meta.url));
const TSCONFIG = join(ROOT, 'tests', 'front', 'tsconfig.check.json');
const SCREENS_TSCONFIG = join(ROOT, 'tests', 'front', 'tsconfig.screens.json');
const GUEST_TSCONFIG = join(ROOT, 'tests', 'front', 'tsconfig.guest.json');
const WEB = join(ROOT, 'web');
const WEB_JS = join(WEB, 'js');
const WEB_GUEST = join(WEB, 'guest');

function readJson(file) {
  return JSON.parse(readFileSync(file, 'utf8'));
}

const isModule = (file) => /\.(?:js|ts)$/.test(file);

function filesUnder(dir) {
  return readdirSync(dir).flatMap((name) => {
    const path = join(dir, name);
    return statSync(path).isDirectory() ? filesUnder(path) : [path];
  });
}

// Fail closed on unknown pattern shapes rather than guessing which modules are covered.
function modulesSelectedBy(configPath, pattern, expectedDir = WEB_JS) {
  const shape = pattern.match(/^(.*)\/\*\*\/\*([^*/]+)$/);
  assert.ok(shape, `unsupported typecheck pattern ${pattern}: expected <dir>/**/*<suffix>`);
  const [, dir, suffix] = shape;
  assert.equal(resolve(dirname(configPath), dir), expectedDir, `pattern ${pattern} must select under ${relative(ROOT, expectedDir)}`);
  return filesUnder(expectedDir).filter((file) => file.endsWith(suffix));
}

test('tsconfig.check.json is valid JSON with a no-emit, TS-checking setup', () => {
  const config = readJson(TSCONFIG);
  assert.equal(config.compilerOptions.noEmit, true);
  assert.equal(config.compilerOptions.allowJs, false);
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
  const pure = check.include.flatMap((pattern) => modulesSelectedBy(TSCONFIG, pattern));
  const display = screens.include.flatMap((pattern) => modulesSelectedBy(SCREENS_TSCONFIG, pattern));
  const excluded = new Set(screens.exclude.flatMap((pattern) => modulesSelectedBy(SCREENS_TSCONFIG, pattern)));
  const screensChecked = display.filter((file) => !excluded.has(file));
  const overlap = pure.filter((file) => screensChecked.includes(file));
  assert.deepEqual(overlap, [], `modules checked by both configurations: ${overlap.map((f) => relative(ROOT, f)).join(', ')}`);
  const covered = new Set([...pure, ...screensChecked]);
  const everyModule = filesUnder(WEB_JS).filter((file) => isModule(file));
  const uncovered = everyModule.filter((file) => !covered.has(file));
  assert.deepEqual(uncovered, [], `web/js modules no typecheck configuration covers: ${uncovered.map((f) => relative(ROOT, f)).join(', ')}`);
  assert.equal(covered.size, everyModule.length);
});

test('no .ts file under web/ escapes the typecheck configurations', () => {
  const covered = new Set([
    ...[TSCONFIG, SCREENS_TSCONFIG].flatMap((config) => readJson(config).include.flatMap((pattern) => modulesSelectedBy(config, pattern))),
    ...readJson(GUEST_TSCONFIG).include.flatMap((pattern) => modulesSelectedBy(GUEST_TSCONFIG, pattern, WEB_GUEST)),
  ]);
  const escaped = filesUnder(WEB)
    .filter((file) => file.endsWith('.ts') && !relative(WEB, file).startsWith('vendor') && !covered.has(file));
  assert.deepEqual(escaped.map((f) => relative(ROOT, f)), [], 'add the folder to a tests/front/tsconfig.*.json');
});

test('both configurations refuse TypeScript that needs more than removing its types', () => {
  for (const config of [TSCONFIG, SCREENS_TSCONFIG, GUEST_TSCONFIG]) {
    const { allowImportingTsExtensions, erasableSyntaxOnly, verbatimModuleSyntax } = readJson(config).compilerOptions;
    assert.deepEqual({ allowImportingTsExtensions, erasableSyntaxOnly, verbatimModuleSyntax },
      { allowImportingTsExtensions: true, erasableSyntaxOnly: true, verbatimModuleSyntax: true });
  }
});

test('tsconfig.check.json and tsconfig.screens.json only include .ts modules', () => {
  for (const configPath of [TSCONFIG, SCREENS_TSCONFIG]) {
    const config = readJson(configPath);
    assert.equal(config.compilerOptions.allowJs, false, `${relative(ROOT, configPath)} must set allowJs: false`);
    for (const pattern of [...(config.include || []), ...(config.exclude || [])]) {
      assert.ok(pattern.endsWith('.ts'), `${relative(ROOT, configPath)} pattern ${pattern} must target .ts only`);
    }
  }
});

test('all three tsconfig files enforce strict TypeScript mode without relaxing implicit-any or null checks', () => {
  for (const configPath of [TSCONFIG, SCREENS_TSCONFIG, GUEST_TSCONFIG]) {
    const { strict, noImplicitAny, strictNullChecks, allowJs } = readJson(configPath).compilerOptions;
    const name = relative(ROOT, configPath);
    assert.equal(strict, true, `${name} must set strict: true`);
    assert.notEqual(noImplicitAny, false, `${name} must not disable noImplicitAny`);
    assert.notEqual(strictNullChecks, false, `${name} must not disable strictNullChecks`);
    assert.equal(allowJs, false, `${name} must set allowJs: false`);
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
