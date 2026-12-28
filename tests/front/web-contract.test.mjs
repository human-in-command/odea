
import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync, readdirSync } from 'node:fs';

const ROOT = new URL('../../', import.meta.url);
const GENERATED = readFileSync(new URL('tests/front/types/api.generated.d.ts', ROOT), 'utf8');
const CEILING = JSON.parse(readFileSync(new URL('tests/front/types/api-untyped-ceiling.json', ROOT), 'utf8'));
const WEB = new URL('web/js/', ROOT);
function walkJs(dir, prefix = '') {
  const out = [];
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const rel = prefix ? `${prefix}/${entry.name}` : entry.name;
    if (entry.isDirectory()) out.push(...walkJs(new URL(`${entry.name}/`, dir), rel));
    else if (/\.(?:js|ts)$/.test(entry.name)) out.push(rel);
  }
  return out.sort();
}

const MODULES = walkJs(WEB)
  .map((f) => ({ file: f, src: readFileSync(new URL(f, WEB), 'utf8') }));

const ROUTES = new Set([...GENERATED.matchAll(/^ {2}'([A-Z]+ [^']+)': /gm)].map((m) => m[1]));

function balanced(src, open) {
  let depth = 0;
  for (let i = open; i < src.length; i++) {
    if (src[i] === '(') depth++;
    else if (src[i] === ')' && --depth === 0) return src.slice(open + 1, i);
  }
  return '';
}

function args(text) {
  const out = [];
  let depth = 0;
  let cur = '';
  for (const c of text) {
    if ('([{'.includes(c)) depth++;
    if (')]}'.includes(c)) depth--;
    if (c === ',' && depth === 0) { out.push(cur.trim()); cur = ''; } else cur += c;
  }
  out.push(cur.trim());
  return out;
}

function literals(expr) {
  return [...expr.matchAll(/'([^']*)'|"([^"]*)"|`([^`]*)`/g)]
    .map((m) => (m[1] ?? m[2] ?? m[3]).split('?')[0]);
}

function samePath(literal, routePath) {
  const re = routePath.replace(/[.*+?^$()|[\]\\]/g, '\\$&').replace(/\\?\{[^}]+\\?\}|\{[^}]+\}/g, '[^/]+');
  return new RegExp(`^${re}$`).test(literal);
}

function resolved(name, src) {
  const def = src.match(new RegExp(`const ${name} = ([^;\\n]+)`));
  if (!def) return [];
  const call = def[1].match(/^(\w+)\(/);
  if (!call) return literals(def[1]);
  const owner = MODULES.find((m) => m.src.includes(`export function ${call[1]}(`));
  if (!owner) return [];
  const start = owner.src.indexOf(`export function ${call[1]}(`);
  const body = owner.src.slice(owner.src.indexOf('{', owner.src.indexOf(')', start)), owner.src.indexOf('\n}\n', start));
  return [...body.matchAll(/return ([^;]+);/g)].flatMap((m) => literals(m[1]));
}

const ANNOTATIONS = MODULES.flatMap(({ file, src }) => [...src.matchAll(/Reply<'([A-Z]+) ([^']+)'>/g)]
  .map((m) => ({ file, src, at: m.index, method: m[1], path: m[2] })));

test('the screens name at least the three routes of the first typed screens', () => {
  const named = new Set(ANNOTATIONS.map((a) => `${a.method} ${a.path}`));
  for (const r of ['GET /api/v3/ui/usage', 'GET /api/v3/ui/settings/auto-handoff', 'GET /api/v3/ui/people']) {
    assert.ok(named.has(r), `no module names ${r}`);
  }
});

test('every Reply<route> names a JSON route of the generated contract', () => {
  for (const a of ANNOTATIONS) {
    assert.ok(ROUTES.has(`${a.method} ${a.path}`), `${a.file}: ${a.method} ${a.path} is not in api.generated.d.ts`);
  }
});

function checkReplyCall(a) {
  const asserted = a.src.slice(0, a.at).endsWith(' as Promise<');
  let slice;
  if (asserted) {
    const before = a.src.slice(Math.max(0, a.at - 200), a.at);
    const matches = [...before.matchAll(/\b(?:api|call)\(/g)];
    if (!matches.length) return false;
    slice = before.slice(matches[matches.length - 1].index);
  } else {
    const after = a.src.slice(a.at);
    const callAt = after.search(/\b(?:api|call)\(/);
    if (callAt < 0 || callAt > 200) return false;
    slice = after.slice(callAt);
  }
  const openAt = slice.indexOf('(');
  const fnName = slice.slice(0, openAt);
  const [method, path] = args(balanced(slice, openAt));
  assert.equal(method, `'${a.method}'`, `${a.file}: Reply<'${a.method} ${a.path}'> on ${fnName}(${method}, …) call`);
  const candidates = /^\w+$/.test(path) ? resolved(path, a.src) : literals(path);
  assert.ok(candidates.length > 0 && candidates.every((l) => samePath(l, a.path)),
    `${a.file}: Reply<'${a.method} ${a.path}'> on ${fnName}(${method}, ${path}), which reads ${candidates.join(', ') || 'an unknown path'}`);
  return true;
}

test('a Reply<route> on an api() or call() call types the route that call really reads', () => {
  let calls = 0;
  for (const a of ANNOTATIONS) {
    if (checkReplyCall(a)) calls++;
  }
  assert.ok(calls >= 3, `only ${calls} annotated api()/call() calls found`);
});

test('a wrong Reply<route> on a call() assertion is rejected', () => {
  const src = "const a = (call('POST', '/api/v3/ui/invitations/preview', body) as Promise<Reply<'POST /api/v3/ui/organizations'>>);";
  const m = /Reply<'([A-Z]+) ([^']+)'>/.exec(src);
  assert.throws(() => checkReplyCall({ file: 'synthetic.ts', src, at: m.index, method: m[1], path: m[2] }));
});

test('the count of Untyped in the generated contract stays under its descending ceiling', () => {
  const count = GENERATED.split('\n')
    .filter((l) => !/^\s*(\/\/|\/\*\*)/.test(l) && !l.startsWith('export type Untyped'))
    .reduce((n, l) => n + (l.match(/\bUntyped\b/g) || []).length, 0);
  assert.ok(count <= CEILING.untyped, `${count} Untyped, over the ceiling ${CEILING.untyped}: type the Go response instead (a lower count passes; lower the ceiling in tests/front/types/api-untyped-ceiling.json)`);
});

test('the Usage row carries requests_measure, required, with its closed list', () => {
  const row = GENERATED.match(/export interface SessionUiUsageSessionItem \{[^}]*\}/);
  assert.ok(row, 'SessionUiUsageSessionItem is missing');
  assert.match(row[0], /\n {2}requests_measure: Apiv3MeasureState;\n/);
  assert.match(GENERATED, /export type Apiv3MeasureState = 'measured' \| 'not_reported';/);
});
