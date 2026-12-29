import test from 'node:test';
import assert from 'node:assert/strict';

import { installFakeDom } from './network-test-helpers.mjs';

const env = installFakeDom();
env.mountNetworkDom();

const load = (path) => import(new URL(`../../../web/js/${path}`, import.meta.url));
const { setAppLanguage } = await load('i18n/i18n-pure.ts');
const bundle = await load('network/network-bundle.ts');
const { recovery } = await load('network/network-recovery.ts');
const { selectRendered } = await load('network/network-renders.ts');

setAppLanguage('en');
selectRendered('circuit', { keep: false });

const scripts = () => env.doc.head.childNodes.filter((n) => String(n.src).includes('agora-3d'));
const notice = () => env.doc.querySelector('#graph-wrap .scene-notice');

test('a failed library says so, and a new try loads it again under another URL', () => {
  let arrived = 0;
  bundle.whenBundle3d(() => { arrived++; });
  assert.equal(notice(), null);
  const [first] = scripts();
  first.onerror();
  assert.equal(bundle.bundle3d, 'echec');
  assert.equal(notice().dataset.state, 'failed');

  bundle.whenBundle3d(() => {});
  assert.equal(scripts().length, 0, 'the refresh of the data does not retry by itself');

  notice().querySelector('button').click();
  const [second] = scripts();
  assert.notEqual(second.src, first.src);
  assert.equal(notice().dataset.state, 'waiting');

  env.win.AgoraVendor3D = {};
  second.onload();
  assert.equal(bundle.bundle3d, 'pret');
  assert.equal(arrived, 1);
  assert.equal(recovery.state(), 'shown');
  assert.equal(notice(), null);
});
