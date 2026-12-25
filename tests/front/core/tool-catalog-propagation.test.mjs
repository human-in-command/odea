// Modules derive tool tables at import time: copy web/js to a temp dir and
// append a fake sheet to tools.js before importing any consumer.
import assert from 'node:assert/strict';
import { cpSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { after, test } from 'node:test';
import { fileURLToPath, pathToFileURL } from 'node:url';

const source = fileURLToPath(new URL('../../../web/js/', import.meta.url));
const dossier = mkdtempSync(join(tmpdir(), 'agora-214-'));
after(() => rmSync(dossier, { recursive: true, force: true }));
cpSync(source, dossier, { recursive: true });
const fiche = join(dossier, 'core/tools.js');
writeFileSync(fiche, readFileSync(fiche, 'utf8') + `
TOOLS.factice = { family: 'fac', name: 'Fac', icon: 'codex', account: 'glm',
  provider: 'acme', auto_read: true };
FAMILIES.fac = { effort_tool: 'factice' };
`);
const imp = (n) => import(pathToFileURL(join(dossier, n)).href);
const R = await imp('network/network-pure.js');
const A = await imp('activity/activity-pure.js');
const G = await imp('sessions/session-actions-pure.js');
const F = await imp('plans/plan-metering.js');
const I = await imp('network/network-icons.js');
const O = await imp('core/tools.js');

test('synthetic tool: network scene, activity, effort, plans', () => {
  assert.equal(R.toolOf('factice'), 'codex');
  assert.equal(R.accountOf('factice', null), 'glm');
  assert.equal(A.shortTool('factice'), 'Fac');
  assert.equal(G.noHotEffortCause('factice'),
    'l’effort d’une session factice se pose à son lancement ; la relève le reprend tel quel');
  const hist = { start: '2026-11-13T00:00:00Z', step_min: 60,
    sessions: [{ tool: 'factice', slices: [{ t: '2026-11-13T00:00:00Z', input: 10, output: 5 }] }] };
  assert.deepEqual([...F.tokensByProvider(hist, 3).keys()], ['acme']);
});

