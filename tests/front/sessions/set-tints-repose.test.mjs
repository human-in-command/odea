import { test } from 'node:test';
import assert from 'node:assert/strict';

test('Sessions repaints its shades after another screen posted its registers', async () => {
  const el = () => new Proxy({}, { get: (t, k) => (k in t ? t[k] : (k === 'style' || k === 'classList' || k === 'dataset' ? new Proxy({}, { get: () => () => {} }) : () => el())), set: (t, k, v) => { t[k] = v; return true; } });
  const keys = ['window', 'matchMedia', 'addEventListener', 'document', 'navigator', 'localStorage'];
  const prev = Object.fromEntries(keys.map((k) => [k, Object.getOwnPropertyDescriptor(globalThis, k)]));
  globalThis.window ??= globalThis;
  globalThis.matchMedia ??= () => ({ matches: false, addEventListener() {}, removeEventListener() {}, addListener() {}, removeListener() {} });
  globalThis.window.matchMedia ??= globalThis.matchMedia;
  globalThis.addEventListener ??= () => {};
  globalThis.document ??= el();
  if (!Object.getOwnPropertyDescriptor(globalThis, 'navigator')) Object.defineProperty(globalThis, 'navigator', { value: { userAgent: 'node', language: 'fr' }, writable: true, configurable: true });
  globalThis.localStorage ??= { getItem: () => null, setItem: () => {}, removeItem: () => {} };
  try {
    const { clearTints, repaintSessionTints, sessionStyle } = await import('../../../web/js/core/core-ident.ts');
    const { setSessionPalette, setTints } = await import('../../../web/js/sessions/sessions-shared.ts');
    setSessionPalette(new Map([['lien', 1]]), new Map());
    setTints(null, { aaa: 3 });
    const first = sessionStyle('aaa', 'lien');
    clearTints({ slots: { lien: 5 }, colors: {}, takeovers: {}, shades: {} });
    assert.notEqual(sessionStyle('aaa', 'lien'), first);
    setTints(null, { aaa: 3 });
    assert.equal(sessionStyle('aaa', 'lien'), first);

    const css = new Map(sessionStyle('aaa', 'lien').split(';').map((d) => d.split(':')));
    const painted = { style: { getPropertyValue: (k) => css.get(k), setProperty: (k, v) => css.set(k, v) } };
    const before = css.get('--sess');
    clearTints({ slots: { lien: 16 }, colors: {}, takeovers: {}, shades: {} });
    repaintSessionTints({ querySelectorAll: () => [painted] });
    assert.notEqual(css.get('--sess'), before);

    const specialRepo = "my'repo(1)";
    clearTints({ slots: { [specialRepo]: 2 }, colors: {}, takeovers: {}, shades: {} });
    const specialStyle = sessionStyle('aaa', specialRepo);
    const specialCss = new Map(specialStyle.split(';').map((d) => d.split(':')));
    assert.equal(specialCss.get('--sess-of'), 'aaa my%27repo%281%29');
    const specialPainted = { style: { getPropertyValue: (k) => specialCss.get(k), setProperty: (k, v) => specialCss.set(k, v) } };
    let skippedWrites = 0;
    const incomplete = { style: { getPropertyValue: () => 'aaa', setProperty: () => { skippedWrites++; } } };
    const empty = { style: { getPropertyValue: () => '', setProperty: () => { skippedWrites++; } } };
    clearTints({ slots: { [specialRepo]: 14 }, colors: {}, takeovers: {}, shades: {} });
    const expectedAfter = new Map(sessionStyle('aaa', specialRepo).split(';').map((d) => d.split(':')));
    repaintSessionTints({ querySelectorAll: () => [incomplete, empty, specialPainted] });
    assert.equal(skippedWrites, 0);
    assert.equal(specialCss.get('--sess'), expectedAfter.get('--sess'));
    assert.equal(specialCss.get('--sess-light'), expectedAfter.get('--sess-light'));
  } finally {
    for (const k of keys) {
      if (prev[k]) Object.defineProperty(globalThis, k, prev[k]);
      else delete globalThis[k];
    }
  }
});
