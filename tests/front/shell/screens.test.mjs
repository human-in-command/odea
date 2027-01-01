
import assert from 'node:assert/strict';
import { existsSync, readFileSync } from 'node:fs';
import path from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

import {
  DEFAULT_SCREEN,
  SCREENS,
  fastBeatViewIds,
  filteredViewIds,
  formerScreenHeads,
  moreViewIds,
  pollZoneOf,
  routeOfScreen,
  screenById,
  isRecentReadingAnswer,
  redirectForAccount,
  screenByRoute,
  viewForPathHead,
} from '../../../web/js/shell/screens-pure.ts';
import { DICT } from '../../../web/js/i18n/i18n-pure.ts';

const TEST_DIR = path.dirname(fileURLToPath(import.meta.url));
const REPO_ROOT = path.resolve(TEST_DIR, '..', '..', '..');
const JS_DIR = path.join(REPO_ROOT, 'web', 'js');
const SW_PATH = path.join(REPO_ROOT, 'web', 'pwa', 'sw.js');
const STATIC_GO_PATH = path.join(REPO_ROOT, 'server', 'internal', 'adapters', 'httpapi', 'static.go');

test('screen registry entries have unique ids, routes, and former routes', () => {
  assert.ok(SCREENS.length >= 12, 'expected at least 12 registered screens');
  const ids = new Set();
  const routes = new Set();
  const former = new Set();
  for (const s of SCREENS) {
    assert.ok(s.id && !ids.has(s.id), `duplicate or empty id: ${s.id}`);
    ids.add(s.id);
    assert.ok(!routes.has(s.route), `duplicate route: ${s.route}`);
    routes.add(s.route);
    for (const f of s.formerRoutes) {
      assert.ok(!former.has(f), `duplicate former route: ${f}`);
      former.add(f);
    }
  }
  assert.ok(ids.has(DEFAULT_SCREEN), 'DEFAULT_SCREEN must be registered');
});

test('screen lookup helpers resolve ids, routes, and fallback defaults', () => {
  assert.equal(screenById('pourtoi')?.route, '');
  assert.equal(screenById('depots')?.route, 'projects');
  assert.equal(screenById('unknown'), null);
  assert.equal(screenByRoute('')?.id, 'pourtoi');
  assert.equal(screenByRoute('network')?.id, 'reseau');
  assert.equal(screenByRoute('missing'), null);
  assert.equal(viewForPathHead('machines'), 'postes');
  assert.equal(viewForPathHead('unknown-path'), DEFAULT_SCREEN);
  assert.equal(routeOfScreen('abonnements'), 'subscriptions');
  assert.equal(routeOfScreen('pourtoi'), '');
  assert.equal(routeOfScreen('missing'), '');
});

test('derived policy lists match expected screen rules', () => {
  const former = formerScreenHeads();
  assert.equal(former.fils, 'threads');
  assert.equal(former.pourtoi, '');
  assert.equal(former['for-you'], '');
  assert.equal(former.enrolements, 'machines');
  assert.equal(former.depots, 'projects');
  assert.equal(former.connexions, 'logins');
  assert.equal(viewForPathHead('logins'), 'account');
  assert.equal(screenById('account').titleKey, 'menu.account');

  assert.deepEqual(
    filteredViewIds(),
    ['pourtoi', 'threads', 'depots', 'documents', 'reseau', 'personnes', 'consommation', 'sessions', 'postes'],
  );
  assert.deepEqual(fastBeatViewIds(), ['postes']);
  assert.deepEqual(moreViewIds(), ['depots', 'reseau', 'personnes', 'structures', 'consommation', 'abonnements', 'postes']);
  assert.equal(pollZoneOf('threads'), '.thread-side');
  assert.equal(pollZoneOf('pourtoi'), null);
  assert.equal(pollZoneOf('unknown'), null);
});

test('every registered screen module exists, is cached by sw.js, and has a loader in screens.ts', () => {
  const swText = readFileSync(SW_PATH, 'utf8');
  const m = swText.match(/const MODULES\s*=\s*\[(.*?)\];/s);
  assert.ok(m, 'web/pwa/sw.js must declare const MODULES = [...]');
  const swModules = new Set([...m[1].matchAll(/'([^']+)'/g)].map((x) => x[1]));
  assert.ok(swModules.has('shell/screens-pure.ts'), 'shell/screens-pure.ts must be in sw.js MODULES');
  assert.ok(swModules.has('shell/screens.ts'), 'shell/screens.ts must be in sw.js MODULES');

  const screensJs = readFileSync(path.join(JS_DIR, 'shell', 'screens.ts'), 'utf8');
  const loadersBlock = screensJs.match(/export const SCREEN_LOADERS(?:\s*:[\s\S]*?)?\s*=\s*\{([\s\S]*?)\n\};/);
  assert.ok(loadersBlock, 'screens.ts must export SCREEN_LOADERS');

  for (const s of SCREENS) {
    assert.ok((s.module.startsWith('./') || s.module.startsWith('../')) && /\.(?:js|ts)$/.test(s.module), `invalid module path: ${s.module}`);
    const file = path.posix.normalize(path.posix.join('shell', s.module));
    assert.ok(existsSync(path.join(JS_DIR, file)), `missing module on disk: ${file}`);
    assert.ok(swModules.has(file), `screen module missing from sw.js MODULES: ${file}`);
    assert.match(
      loadersBlock[1],
      new RegExp(`\\b${s.id}\\s*:`),
      `SCREEN_LOADERS in screens.ts must define loader for ${s.id}`,
    );
  }
});

test('every registered screen title, help, and aria key exists in both FR and EN catalogs', () => {
  for (const s of SCREENS) {
    for (const key of [s.titleKey, s.shortTitleKey, s.helpKey, s.ariaKey]) {
      if (!key) continue;
      assert.ok(Object.hasOwn(DICT.fr, key), `missing FR key ${key} for screen ${s.id}`);
      assert.ok(Object.hasOwn(DICT.en, key), `missing EN key ${key} for screen ${s.id}`);
    }
  }
});

test('every registered screen route and former route is served by Go SPA static.go', () => {
  const staticGo = readFileSync(STATIC_GO_PATH, 'utf8');
  const spaBlock = staticGo.match(/spaRoots\s*:=\s*\[\]string\{([\s\S]*?)\n\t\}/);
  assert.ok(spaBlock, 'static.go must declare spaRoots');
  const spaRoots = new Set([...spaBlock[1].matchAll(/"([^"]+)"/g)].map((x) => x[1]));

  const formerBlock = staticGo.match(/var formerScreens = map\[string\]string\{([\s\S]*?)\n\}/);
  assert.ok(formerBlock, 'static.go must declare formerScreens');
  const goFormer = new Set([...formerBlock[1].matchAll(/"([^"]+)":/g)].map((x) => x[1]));

  for (const s of SCREENS) {
    if (s.route !== '') {
      assert.ok(spaRoots.has(s.route), `route ${s.route} (screen ${s.id}) missing from static.go spaRoots`);
    }
    for (const f of s.formerRoutes) {
      assert.ok(goFormer.has(f), `former route ${f} (screen ${s.id}) missing from static.go formerScreens`);
    }
  }
});

// #2020: an empty answer of /api/v3/ui/recent is ignored before the reading is recorded, so
// the next read starts again from the same point.
test('an empty answer of the recent activity read is ignored (#2020)', () => {
  for (const empty of [null, undefined, '', 0, false]) {
    assert.equal(isRecentReadingAnswer(empty), false, `ignored: ${JSON.stringify(empty)}`);
  }
  assert.equal(isRecentReadingAnswer({ last_id: 7, activity_rev: 3 }), true);
  assert.equal(isRecentReadingAnswer({}), true);
});

test('an administration account reaches only Administration and My account, by menu or address', () => {
  assert.deepEqual(SCREENS.filter((s) => s.administration).map((s) => s.id), ['admin', 'account']);
  for (const s of SCREENS) {
    const expected = s.administration ? null : '/admin';
    assert.equal(redirectForAccount('administration', `/${s.route}`), expected, s.id);
    assert.equal(redirectForAccount('person', `/${s.route}`), null, s.id);
  }
  for (const address of ['/', '/threads/12/doc/d3', '/go/message/4', '/document/1/2', '/unknown']) {
    assert.equal(redirectForAccount('administration', address), '/admin', address);
    assert.equal(redirectForAccount('person', address), null, address);
  }
});
