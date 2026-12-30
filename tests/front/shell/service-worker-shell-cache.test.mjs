
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import vm from 'node:vm';
import { fileURLToPath } from 'node:url';

const SW = readFileSync(fileURLToPath(new URL('../../../web/pwa/sw.js', import.meta.url)), 'utf8');
const ORIGINE = 'https://odea.test';

function reponse(corps, statut = 200) {
  return {
    ok: statut >= 200 && statut < 300,
    status: statut,
    body: corps,
    clone() { return reponse(corps, statut); },
    async json() { return JSON.parse(corps); },
  };
}

function environnement({ version, contenus = {}, horsLigne = false, feuilles = [], modules = undefined, strictAddAll = false }) {
  const nomsCaches = new Map();
  const fetchAppels = [];
  const versionsLues = [];
  const addAllAppels = [];
  let versionCourante = version;
  let modulesCourants = modules;
  let coupe = horsLigne;

  const duReseau = (chemin) => contenus[chemin] === undefined
    ? reponse('inconnu au réseau : ' + chemin, 404)
    : reponse(contenus[chemin]);

  async function fetch(entree) {
    const brut = typeof entree === 'string' ? entree : entree.url;
    const url = new URL(brut, ORIGINE);
    const chemin = url.origin === ORIGINE ? `${url.pathname}${url.search}${url.hash}` : brut;
    if (chemin === '/api/v3/ui/version') {
      if (coupe) throw new Error('réseau indisponible');
      versionsLues.push(versionCourante);
      const body = { version: versionCourante, stylesheets: feuilles };
      if (modulesCourants !== undefined) body.modules = modulesCourants;
      return reponse(JSON.stringify(body));
    }
    fetchAppels.push(chemin);
    if (coupe) throw new Error('réseau indisponible');
    return duReseau(chemin);
  }

  const caches = {
    async open(nom) {
      if (!nomsCaches.has(nom)) nomsCaches.set(nom, new Map());
      const entrees = nomsCaches.get(nom);
      return {
        async match(chemin) { return entrees.get(chemin); },
        async put(chemin, r) { entrees.set(chemin, r); },
        async addAll(chemins) {
          addAllAppels.push([...chemins]);
          if (strictAddAll) {
            const staged = [];
            for (const chemin of chemins) {
              const r = duReseau(chemin);
              if (!r.ok) throw new TypeError(`addAll failed (${r.status}): ${chemin}`);
              staged.push([chemin, r]);
            }
            for (const [chemin, r] of staged) entrees.set(chemin, r);
            return;
          }
          for (const chemin of chemins) entrees.set(chemin, duReseau(chemin));
        },
      };
    },
    async keys() { return [...nomsCaches.keys()]; },
    async delete(nom) { return nomsCaches.delete(nom); },
  };

  return { nomsCaches, fetch, caches, fetchAppels, versionsLues, addAllAppels,
           skipWaitingAppels: 0, updateAppels: 0,
           changerVersion: (v) => { versionCourante = v; },
           changerModules: (m) => { modulesCourants = m; },
           changerReseau: (enLigne) => { coupe = !enLigne; } };
}

function charger(env) {
  const ecouteurs = {};
  const self = {
    location: { origin: ORIGINE },
    clients: { claim: async () => {} },
    skipWaiting: async () => { env.skipWaitingAppels += 1; },
    registration: { update: async () => { env.updateAppels += 1; } },
    addEventListener: (type, fn) => { ecouteurs[type] = fn; },
  };
  vm.runInContext(SW, vm.createContext({ self, caches: env.caches, fetch: env.fetch, URL, console }),
                  { filename: 'pwa/sw.js' });
  return ecouteurs;
}

function requete(ecouteurs, chemin, mode = 'same-origin') {
  let tenue = null;
  ecouteurs.fetch({ request: { url: ORIGINE + chemin, mode }, respondWith: (p) => { tenue = p; } });
  return tenue;
}

let n = 0; let echecs = 0;
async function cas(nom, f) {
  n += 1;
  try { await f(); } catch (e) { echecs += 1; console.error(`ÉCHEC : ${nom}\n  ${e.message}`); }
}

const FICHIERS = ['/static/js/app.js', '/static/js/core/core.ts', '/static/js/threads/thread.ts',
  '/static/js/for-you/for-you.ts', '/static/js/composer/composer.js', '/static/js/network/network.ts',
  '/static/js/documents/documents.ts', '/static/js/messages/messages.ts', '/static/js/shell/theme.js',
  '/static/js/messages/reactions.ts'];
const corpsNeufs = (suffixe) => Object.fromEntries(FICHIERS.map((c) => [c, c + ' ' + suffixe]));
const cachePlein = (suffixe) => new Map(FICHIERS.map((c) => [c, reponse(c + ' ' + suffixe)]));

await cas('new version: concurrent requests trigger a single shell precache', async () => {
  const env = environnement({ version: 'v2', contenus: corpsNeufs('v2') });
  env.nomsCaches.set('odea-racine-v1', cachePlein('v1'));
  const ecouteurs = charger(env);
  const reponses = await Promise.all(FICHIERS.map((c) => requete(ecouteurs, c)));
  assert.equal(env.addAllAppels.length, 1, 'addAll parti ' + env.addAllAppels.length + ' fois');
  assert.deepEqual([...env.nomsCaches.keys()].sort(), ['odea-racine-v2']);
  for (let i = 0; i < FICHIERS.length; i += 1)
    assert.equal(reponses[i].body, FICHIERS[i] + ' v2');
});

await cas('single navigation: ten subresources, single version check', async () => {
  const env = environnement({ version: 'v1', contenus: { '/': 'page v1', ...corpsNeufs('v1') } });
  env.nomsCaches.set('odea-racine-v1', cachePlein('v1'));
  const ecouteurs = charger(env);
  const navigation = requete(ecouteurs, '/', 'navigate');
  const reponses = await Promise.all(FICHIERS.map((c) => requete(ecouteurs, c)));
  await navigation;
  assert.equal(env.versionsLues.length, 1, 'versions lues : ' + env.versionsLues.length);
  assert.equal(env.addAllAppels.length, 0);
  assert.deepEqual(env.fetchAppels, ['/']);
  for (let i = 0; i < FICHIERS.length; i += 1)
    assert.equal(reponses[i].body, FICHIERS[i] + ' v1');
});

await cas('two navigations with version change: re-read on each, v2 shell precached once', async () => {
  const contenus = { '/': 'page v1', ...corpsNeufs('v1') };
  const env = environnement({ version: 'v1', contenus });
  const ecouteurs = charger(env);
  await requete(ecouteurs, '/', 'navigate');
  await requete(ecouteurs, '/static/js/app.js');
  assert.deepEqual(env.versionsLues, ['v1']);
  const prechargesAvant = env.addAllAppels.length;
  env.changerVersion('v2');
  Object.assign(contenus, { '/': 'page v2', ...corpsNeufs('v2') });
  await requete(ecouteurs, '/', 'navigate');
  const r = await requete(ecouteurs, '/static/js/app.js');
  assert.deepEqual(env.versionsLues, ['v1', 'v2']);
  assert.equal(env.addAllAppels.length - prechargesAvant, 1);
  assert.deepEqual([...env.nomsCaches.keys()].sort(), ['odea-racine-v2']);
  assert.equal(r.body, '/static/js/app.js v2');
});

await cas('failed version check: next navigation reads version again', async () => {
  const contenus = { '/': 'page v1', ...corpsNeufs('v1') };
  const env = environnement({ version: 'v1', contenus });
  env.nomsCaches.set('odea-racine-v1', cachePlein('v1'));
  const ecouteurs = charger(env);
  env.changerReseau(false);
  const r = await requete(ecouteurs, '/static/js/app.js');
  assert.equal(r.body, '/static/js/app.js v1');
  env.changerReseau(true);
  env.changerVersion('v2');
  Object.assign(contenus, { '/': 'page v2', ...corpsNeufs('v2') });
  await requete(ecouteurs, '/', 'navigate');
  const apres = await requete(ecouteurs, '/static/js/app.js');
  assert.deepEqual(env.versionsLues, ['v2']);  // the failed promise did not stay stuck
  assert.equal(apres.body, '/static/js/app.js v2');
  assert.deepEqual([...env.nomsCaches.keys()].sort(), ['odea-racine-v2']);
});

await cas('new version: separate vendor cache is not purged', async () => {
  const env = environnement({ version: 'v2', contenus: corpsNeufs('v2') });
  env.nomsCaches.set('odea-racine-v1', cachePlein('v1'));
  env.nomsCaches.set('odea-vendor-1', new Map([
    ['/static/vendor/mermaid/mermaid.min.js', reponse('mermaid')],
    ['/static/vendor/katex/katex.min.js', reponse('katex')],
  ]));
  const ecouteurs = charger(env);
  const r = await requete(ecouteurs, '/static/js/app.js');
  assert.equal(r.body, '/static/js/app.js v2');
  assert.ok(env.nomsCaches.has('odea-vendor-1'), 'le cache vendor a survécu au changement de version');
  assert.equal(env.nomsCaches.get('odea-vendor-1').get('/static/vendor/mermaid/mermaid.min.js').body, 'mermaid');
  assert.deepEqual([...env.nomsCaches.keys()].filter((nom) => nom.startsWith('odea-racine')), ['odea-racine-v2']);
});

await cas('vendor: served from its own cache without reading version', async () => {
  const env = environnement({ version: 'v1', contenus: {} });
  env.nomsCaches.set('odea-vendor-1', new Map([['/static/vendor/mermaid/mermaid.min.js', reponse('mermaid')]]));
  const ecouteurs = charger(env);
  const r = await requete(ecouteurs, '/static/vendor/mermaid/mermaid.min.js');
  assert.equal(r.body, 'mermaid');
  assert.deepEqual(env.versionsLues, []);  // the vendor files do not depend on the front version
});

await cas('offline: unreadable version falls back to existing shell cache', async () => {
  const env = environnement({ version: 'v1', contenus: {}, horsLigne: true });
  env.nomsCaches.set('odea-racine-v1', cachePlein('v1'));
  const ecouteurs = charger(env);
  const r = await requete(ecouteurs, '/static/js/app.js');
  assert.equal(r.body, '/static/js/app.js v1');
});

await cas('offline: navigation serves page from cache', async () => {
  const env = environnement({ version: 'v1', contenus: {}, horsLigne: true });
  env.nomsCaches.set('odea-racine-v1', new Map([['/', reponse('page v1')]]));
  const ecouteurs = charger(env);
  const r = await requete(ecouteurs, '/', 'navigate');
  assert.equal(r.body, 'page v1');
});

await cas('activation: old caches are removed, vendor cache remains', async () => {
  const env = environnement({ version: 'v1', contenus: {} });
  env.nomsCaches.set('odea-racine-v1', new Map());
  env.nomsCaches.set('odea-vendor-1', new Map());
  env.nomsCaches.set('agora-shell-v42', new Map());  // the cache of the former SW
  const ecouteurs = charger(env);
  const tenues = new Set();
  ecouteurs.activate({ waitUntil: (p) => tenues.add(p) });
  await Promise.all(tenues);
  assert.deepEqual([...env.nomsCaches.keys()].sort(), ['odea-racine-v1', 'odea-vendor-1']);
});

await cas('static/css/ stylesheet known by version joins shell and is served from cache', async () => {
  const feuille = '/static/css/essai.css';
  const env = environnement({ version: 'v2', feuilles: [feuille],
                              contenus: { ...corpsNeufs('v2'), [feuille]: 'feuille v2' } });
  env.nomsCaches.set('odea-racine-v1', cachePlein('v1'));
  const ecouteurs = charger(env);
  const tenue = requete(ecouteurs, feuille);
  assert.ok(tenue, 'le SW laisse passer la feuille au réseau');
  assert.equal((await tenue).body, 'feuille v2');
  assert.equal(env.addAllAppels.length, 1);
  assert.ok(env.addAllAppels[0].includes(feuille), 'la feuille manque au shell préchargé');
  assert.deepEqual(env.fetchAppels.filter((c) => c === feuille), []);
});

const SHELL_CORE_FILES = {
  '/': 'page v2',
  '/static/odea.css': 'css v2',
  '/static/icons/icon-64.png?v=3': 'icon',
};

await cas('install calls skipWaiting after precaching succeeds, and skips it when offline', async () => {
  const envOk = environnement({
    version: 'v2',
    modules: FICHIERS,
    strictAddAll: true,
    contenus: { ...SHELL_CORE_FILES, ...corpsNeufs('v2') },
  });
  const ecouteursOk = charger(envOk);
  const heldOk = new Set();
  ecouteursOk.install({ waitUntil: (p) => heldOk.add(p) });
  await Promise.all(heldOk);
  assert.equal(envOk.skipWaitingAppels, 1, 'skipWaiting must be called after atomic precache');
  assert.deepEqual([...envOk.nomsCaches.keys()].sort(), ['odea-racine-v2']);

  const envOff = environnement({ version: 'v2', horsLigne: true, strictAddAll: true });
  const ecouteursOff = charger(envOff);
  const heldOff = new Set();
  ecouteursOff.install({ waitUntil: (p) => heldOff.add(p) });
  await assert.rejects(() => Promise.all(heldOff));
  assert.equal(envOff.skipWaitingAppels, 0, 'skipWaiting must not run when offline install fails');
});

await cas('version payload modules list lets an older SW precache cleanly after module removal or addition', async () => {
  const liveModules = ['/static/js/app.js', '/static/js/brand-new-module.js'];
  const env = environnement({
    version: 'v2',
    modules: liveModules,
    strictAddAll: true,
    contenus: {
      ...SHELL_CORE_FILES,
      '/static/js/app.js': '/static/js/app.js v2',
      '/static/js/brand-new-module.js': '/static/js/brand-new-module.js v2',
    },
  });
  env.nomsCaches.set('odea-racine-v1', cachePlein('v1'));
  const ecouteurs = charger(env);
  const rApp = await requete(ecouteurs, '/static/js/app.js');
  const rNew = await requete(ecouteurs, '/static/js/brand-new-module.js');
  assert.equal(env.addAllAppels.length, 1);
  assert.equal(rApp.body, '/static/js/app.js v2');
  assert.equal(rNew.body, '/static/js/brand-new-module.js v2');
  assert.deepEqual([...env.nomsCaches.keys()].sort(), ['odea-racine-v2']);
});

await cas('online precache 404 cleans empty cache, triggers SW update, and serves live network asset instead of stale v1', async () => {
  const env = environnement({
    version: 'v2',
    strictAddAll: true,
    contenus: { '/static/js/app.js': '/static/js/app.js v2' },
  });
  env.nomsCaches.set('odea-racine-v1', cachePlein('v1'));
  const ecouteurs = charger(env);
  const r = await requete(ecouteurs, '/static/js/app.js');
  assert.equal(r.body, '/static/js/app.js v2', 'must serve fresh live module rather than stale v1 cache');
  assert.equal(env.updateAppels, 1, 'must nudge browser to update SW script');
  assert.deepEqual([...env.nomsCaches.keys()], ['odea-racine-v1'], 'failed v2 cache must be deleted');
  assert.equal(env.nomsCaches.get('odea-racine-v1').get('/static/js/app.js').body, '/static/js/app.js v1');
});

await cas('online precache failure still degrades to stale cache when live fetch is unavailable', async () => {
  const env = environnement({
    version: 'v2',
    strictAddAll: true,
    contenus: {},
  });
  env.nomsCaches.set('odea-racine-v1', cachePlein('v1'));
  const ecouteurs = charger(env);
  const r = await requete(ecouteurs, '/static/js/app.js');
  assert.equal(r.body, '/static/js/app.js v1', 'must fall back to stale cache when live fetch is not ok');
  assert.equal(env.updateAppels, 1);
  assert.deepEqual([...env.nomsCaches.keys()], ['odea-racine-v1']);
});

await cas('a .ts module of the server list is precached, then served from the cache', async () => {
  const module = '/static/js/core/typed.ts';
  const env = environnement({
    version: 'v2', modules: [module], strictAddAll: true,
    contenus: { ...SHELL_CORE_FILES, [module]: 'typed v2' },
  });
  const ecouteurs = charger(env);
  const first = await requete(ecouteurs, module);
  assert.equal(first.body, 'typed v2');
  assert.ok(env.addAllAppels[0].includes(module), 'the .ts module is missing from the precache');
  env.changerReseau(false);
  const offline = await requete(ecouteurs, module);
  assert.equal(offline.body, 'typed v2');
});

await cas('a cache filled by a worker without .ts modules is completed at install', async () => {
  const typed = '/static/js/core/typed.ts';
  const env = environnement({
    version: 'v2', modules: ['/static/js/app.js', typed], strictAddAll: true,
    contenus: { [typed]: 'typed v2' },
  });
  env.nomsCaches.set('odea-racine-v2', cachePlein('v2'));
  const ecouteurs = charger(env);
  let installed = null;
  ecouteurs.install({ waitUntil: (p) => { installed = p; } });
  await installed;
  assert.deepEqual(env.addAllAppels, [[typed]]);
  await requete(ecouteurs, '/static/js/app.js');
  assert.equal(env.addAllAppels.length, 1);
  env.changerReseau(false);
  const offline = await requete(ecouteurs, typed);
  assert.equal(offline.body, 'typed v2');
});

await cas('a failed completion keeps the cache and is tried again at the next navigation', async () => {
  const typed = '/static/js/core/typed.ts';
  const contenus = { '/': 'page v2' };
  const env = environnement({ version: 'v2', modules: [typed], strictAddAll: true, contenus });
  env.nomsCaches.set('odea-racine-v2', cachePlein('v2'));
  const ecouteurs = charger(env);
  const first = await requete(ecouteurs, '/static/js/app.js');
  await requete(ecouteurs, '/static/js/core/core.ts');
  assert.equal(first.body, '/static/js/app.js v2');
  assert.equal(env.addAllAppels.length, 1, 'one attempt per navigation');
  assert.deepEqual([...env.nomsCaches.keys()], ['odea-racine-v2']);
  contenus[typed] = 'typed v2';
  await requete(ecouteurs, '/', 'navigate');
  await requete(ecouteurs, '/static/js/app.js');
  assert.equal(env.addAllAppels.length, 2);
  assert.equal(env.nomsCaches.get('odea-racine-v2').get(typed).body, 'typed v2');
});

await cas('the fetch listener answers the shell and the screens, and leaves the API and v2 to the browser', async () => {
  const env = environnement({ version: 'v1', contenus: { '/': 'page v1', ...corpsNeufs('v1') } });
  const ecouteurs = charger(env);
  const repond = (chemin, mode = 'same-origin') => {
    const tenue = requete(ecouteurs, chemin, mode);
    if (tenue) tenue.catch(() => {});
    return tenue !== null;
  };
  for (const chemin of ['/static/odea.css', '/static/css/threads.css', '/static/js/app.js',
                        '/static/js/threads/thread.ts', '/static/vendor/katex/katex.min.js'])
    assert.equal(repond(chemin), true, chemin);
  assert.equal(repond('/', 'navigate'), true);
  assert.equal(repond('/threads/12/doc/t3', 'navigate'), true);
  for (const chemin of ['/api', '/api/v3/ui/version', '/api/v3/ui/events', '/api/v3/threads/1/messages',
                        '/v2/ui/sw.js', '/v2/ui/'])
    assert.equal(repond(chemin), false, chemin);
  assert.equal(repond('/api/v3/threads/1/messages', 'navigate'), false);
  assert.equal(repond('/v2/ui/', 'navigate'), false);
  for (const chemin of ['/static/unknown.png', '/docs', '/healthz', '/ui/'])
    assert.equal(repond(chemin, 'navigate'), false, chemin);
  const horsOrigine = [];
  ecouteurs.fetch({ request: { url: 'https://autre.test/static/js/app.js', mode: 'same-origin' },
                    respondWith: (p) => { horsOrigine.push(p); } });
  assert.deepEqual(horsOrigine, [], 'other origins are left alone');
});

console.log(`${n - echecs}/${n} cas`);
if (echecs) throw new Error(`${echecs} failure(s)`);
