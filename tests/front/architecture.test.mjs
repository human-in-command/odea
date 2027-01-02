
import assert from 'node:assert/strict';
import { existsSync, readdirSync, readFileSync } from 'node:fs';
import * as nodeModule from 'node:module';
import path from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

import { CLOSED_LISTS } from '../../web/js/core/limits-pure.ts';

const TEST_DIR = path.dirname(fileURLToPath(import.meta.url));
const REPO_ROOT = path.resolve(TEST_DIR, '..', '..');
const WEB_DIR = path.join(REPO_ROOT, 'web');
const JS_DIR = path.join(WEB_DIR, 'js');
const CSS_DIR = path.join(WEB_DIR, 'css');
const SW_PATH = path.join(WEB_DIR, 'pwa', 'sw.js');
const INDEX_PATH = path.join(WEB_DIR, 'index.html');
const AGORA_CSS_PATH = path.join(WEB_DIR, 'odea.css');
const CEILINGS_PATH = path.join(TEST_DIR, 'architecture-ceilings.json');

const textCache = new Map();
const moduleCache = new Map();
const stripCommentsCache = new Map();
const stripCommentsStringsCache = new Map();
const codeWithHolesCache = new Map();
const specifiersCache = new Map();

function readText(filePath) {
  let text = textCache.get(filePath);
  if (text === undefined) {
    text = readFileSync(filePath, 'utf8');
    textCache.set(filePath, text);
  }
  return text;
}

function walkWithExt(dir, ext, prefix = '') {
  const out = [];
  for (const entry of readdirSync(dir, { withFileTypes: true })) {
    const rel = prefix ? `${prefix}/${entry.name}` : entry.name;
    if (entry.isDirectory()) {
      out.push(...walkWithExt(path.join(dir, entry.name), ext, rel));
    } else if (entry.name.endsWith(ext)) {
      out.push(rel);
    }
  }
  return out.sort();
}

function isScreenModule(name) {
  return /\.(?:js|ts)$/.test(name);
}

function isPureModule(name) {
  return /-pure\.(?:js|ts)$/.test(name);
}

function codeOfModule(name, source) {
  return name.endsWith('.ts') ? nodeModule.stripTypeScriptTypes(source) : source;
}

function readModule(filePath) {
  let code = moduleCache.get(filePath);
  if (code === undefined) {
    code = codeOfModule(filePath, readText(filePath));
    moduleCache.set(filePath, code);
  }
  return code;
}

function lineCount(content) {
  if (content === '') return 0;
  return content.split(/\r?\n/).length - (content.endsWith('\n') ? 1 : 0);
}

function withinFrozenCap(actual, frozenOrCap) {
  return actual <= frozenOrCap;
}

// Linear indexOf scan avoids regex backtracking on unclosed HTML comments.
function stripHtmlComments(src) {
  let out = '';
  let pos = 0;
  for (;;) {
    const start = src.indexOf('<!--', pos);
    if (start === -1) {
      out += src.slice(pos);
      break;
    }
    out += src.slice(pos, start);
    const end = src.indexOf('-->', start + 4);
    if (end === -1) break;
    pos = end + 3;
  }
  return out;
}

const REGEX_KEYWORDS = new Set([
  'return', 'typeof', 'case', 'delete', 'void', 'in', 'of',
  'instanceof', 'yield', 'await', 'else', 'do', 'new',
]);

function isAsciiSpace(code) {
  return code === 32 || (code >= 9 && code <= 13);
}

function isWordCharCode(code) {
  return (code >= 97 && code <= 122)
    || (code >= 65 && code <= 90)
    || (code >= 48 && code <= 57)
    || code === 95
    || code === 36;
}

function stripCode(src, keepLiterals, preserveNewlines = false, holes = null) {
  let out = '';
  let segStart = 0;
  let i = 0;
  const n = src.length;
  let prevSig = '';
  let prevWord = '';
  function newlinesOf(start, end) {
    if (!preserveNewlines) return '';
    let count = 0;
    let pos = src.indexOf('\n', start);
    while (pos !== -1 && pos < end) {
      count += 1;
      pos = src.indexOf('\n', pos + 1);
    }
    return count === 0 ? '' : '\n'.repeat(count);
  }
  function regexAllowed() {
    if (prevSig === '') return true;
    if ('(,=:[!&|?;{}+-*%<>^~'.includes(prevSig)) return true;
    return REGEX_KEYWORDS.has(prevWord);
  }
  function skipString(q, record = true) {
    i += 1;
    while (i < n) {
      const ch = src[i];
      if (ch === '\\') { i += 2; continue; }
      if (q === '`' && ch === '$' && src[i + 1] === '{') {
        let depth = 1;
        i += 2;
        const holeStart = i;
        while (i < n && depth > 0) {
          const c2 = src[i];
          if (c2 === "'" || c2 === '"' || c2 === '`') { skipString(c2, false); continue; }
          if (c2 === '/' && src[i + 1] === '/') {
            const j = src.indexOf('\n', i);
            i = j === -1 ? n : j;
            continue;
          }
          if (c2 === '/' && src[i + 1] === '*') {
            const j = src.indexOf('*/', i + 2);
            i = j === -1 ? n : j + 2;
            continue;
          }
          if (c2 === '{') depth += 1;
          else if (c2 === '}') depth -= 1;
          i += 1;
        }
        if (record && holes !== null) holes.push(stripCode(src.slice(holeStart, i - 1), false, false, holes));
        continue;
      }
      if (ch === q) { i += 1; break; }
      if (ch === '\n' && q !== '`') break;
      i += 1;
    }
  }
  while (i < n) {
    const code = src.charCodeAt(i);
    if (code === 47) {
      const nextCode = i + 1 < n ? src.charCodeAt(i + 1) : 0;
      if (nextCode === 47) {
        const start = i;
        const j = src.indexOf('\n', i);
        i = j === -1 ? n : j;
        out += src.slice(segStart, start) + ' ';
        segStart = i;
        continue;
      }
      if (nextCode === 42) {
        const start = i;
        const j = src.indexOf('*/', i + 2);
        i = j === -1 ? n : j + 2;
        out += src.slice(segStart, start) + ' ' + newlinesOf(start, i);
        segStart = i;
        continue;
      }
      if (regexAllowed()) {
        const start = i;
        i += 1;
        let inClass = false;
        while (i < n) {
          const ch = src.charCodeAt(i);
          if (ch === 92) { i += 2; continue; }
          if (ch === 91) inClass = true;
          else if (ch === 93) inClass = false;
          else if (ch === 47 && !inClass) { i += 1; break; }
          else if (ch === 10) break;
          i += 1;
        }
        while (i < n) {
          const f = src.charCodeAt(i);
          if ((f >= 97 && f <= 122) || (f >= 65 && f <= 90)) i += 1;
          else break;
        }
        if (!keepLiterals) {
          out += src.slice(segStart, start) + '/x/' + newlinesOf(start, i);
          segStart = i;
        }
        prevSig = '/';
        prevWord = '';
        continue;
      }
    }
    if (code === 39 || code === 34 || code === 96) {
      const start = i;
      skipString(src[i]);
      if (!keepLiterals) {
        out += src.slice(segStart, start) + '""' + newlinesOf(start, i);
        segStart = i;
      }
      prevSig = '"';
      prevWord = '';
      continue;
    }
    i += 1;
    if (!isAsciiSpace(code) && (code < 128 || !/\s/.test(src[i - 1]))) {
      const c = src[i - 1];
      if (isWordCharCode(code)) prevWord += c;
      else prevWord = '';
      prevSig = c;
    }
  }
  if (segStart < n) out += src.slice(segStart, n);
  return out;
}

function stripComments(src) {
  let out = stripCommentsCache.get(src);
  if (out === undefined) {
    out = stripCode(src, true);
    stripCommentsCache.set(src, out);
  }
  return out;
}

function stripCommentsStrings(src) {
  let out = stripCommentsStringsCache.get(src);
  if (out === undefined) {
    out = stripCode(src, false);
    stripCommentsStringsCache.set(src, out);
  }
  return out;
}

// Strip comments so commented-out imports never count; template-literal
// dynamic imports (vendor loaders) carry no literal specifier and are skipped.
function extractSpecifiers(content) {
  let specs = specifiersCache.get(content);
  if (specs !== undefined) return specs;
  const cleaned = stripComments(content);
  specs = [];
  const patterns = [
    /\bimport\s+(?:[^'";]*?\s+from\s*)?['"]([^'"]+)['"]/g,
    /\bexport\s+[^'";]*?\bfrom\s*['"]([^'"]+)['"]/g,
    /\bimport\s*\(\s*['"]([^'"]+)['"]\s*\)/g,
  ];
  for (const re of patterns) {
    let m;
    while ((m = re.exec(cleaned)) !== null) specs.push(m[1]);
  }
  specifiersCache.set(content, specs);
  return specs;
}

function resolveSpecifier(fromFile, spec) {
  if (spec.startsWith('./') || spec.startsWith('../')) {
    return path.resolve(path.dirname(fromFile), spec);
  }
  if (spec.startsWith('/static/')) {
    return path.join(WEB_DIR, spec.slice('/static/'.length));
  }
  return null;
}

// Lookbehind excludes data property accesses such as overview.window.threads.
function browserGlobalHits(stripped) {
  const patterns = [
    ['document.', /(?<![\w$.])document\./g],
    ['window.', /(?<![\w$.])window\./g],
    ['localStorage.', /(?<![\w$.])localStorage\./g],
    ['sessionStorage.', /(?<![\w$.])sessionStorage\./g],
    ['navigator.', /(?<![\w$.])navigator\./g],
    ['HTMLElement', /(?<![\w$.])HTMLElement\b/g],
    ['MutationObserver', /(?<![\w$.])MutationObserver\b/g],
    ['ResizeObserver', /(?<![\w$.])ResizeObserver\b/g],
    ['IntersectionObserver', /(?<![\w$.])IntersectionObserver\b/g],
  ];
  const hits = {};
  for (const [name, re] of patterns) {
    const count = [...stripped.matchAll(re)].length;
    if (count > 0) hits[name] = count;
  }
  return hits;
}

const JS_FILES = walkWithExt(JS_DIR, '').filter(isScreenModule);
// web/vendor is third-party code: not ours to rename.
const OWN_WEB_FILES = walkWithExt(WEB_DIR, '').filter((f) => !f.startsWith('vendor/'));
const OWN_JS_FILES = OWN_WEB_FILES.filter(isScreenModule);
const CSS_FILES = walkWithExt(CSS_DIR, '.css');
const INDEX_HTML = readText(INDEX_PATH);

function formatArchFailure(location, rule, whatToDo, guide) {
  return `${location}\n  Rule: ${rule}\n  What to do: ${whatToDo}\n  Guide: ${guide}`;
}

test('unit: lineCount follows splitlines semantics (no off-by-one on the final newline)', () => {
  assert.equal(lineCount(''), 0);
  assert.equal(lineCount('a'), 1);
  assert.equal(lineCount('a\n'), 1);
  assert.equal(lineCount('\n'), 1);
  assert.equal(lineCount('a\nb'), 2);
  assert.equal(lineCount('a\nb\n'), 2);
  assert.equal(lineCount('a\r\nb\r\n'), 2);
  assert.equal(lineCount('a\n\n'), 2);
});

test('unit: stripCommentsStrings removes comments and strings, keeps code', () => {
  const src = [
    '// window.location in a line comment',
    'const a = "window.x in a string";',
    '/* document.y in a block comment */',
    'const b = `template ${window.z} text`;',
    'const c = window.real;',
  ].join('\n');
  const stripped = stripCommentsStrings(src);
  assert.ok(!stripped.includes('window.location'), 'line comment must be stripped');
  assert.ok(!stripped.includes('window.x'), 'string literal must be stripped');
  assert.ok(!stripped.includes('document.y'), 'block comment must be stripped');
  assert.ok(!stripped.includes('window.z'), 'template interpolation is part of the literal');
  assert.ok(stripped.includes('window.real'), 'real code access must survive stripping');
});

test('unit: stripHtmlComments removes HTML comments, keeps the rest, tolerates an unclosed comment', () => {
  assert.equal(stripHtmlComments('a<!-- x -->b'), 'ab');
  assert.equal(stripHtmlComments('a<!-- x -->b<!-- y -->c'), 'abc');
  assert.equal(stripHtmlComments('no comment'), 'no comment');
  assert.equal(stripHtmlComments('a<!-- unclosed'), 'a');
  assert.equal(stripHtmlComments('<!--lead-->b'), 'b');
});

test('unit: browser-global patterns catch globals but ignore properties named like globals', () => {
  const sample = 'window.location = a; overview.window.threads; document.title; x.localStorage.y; el.dataset.x;';
  const hits = browserGlobalHits(sample);
  assert.deepEqual(hits, { 'window.': 1, 'document.': 1 });
});

test('unit: extractSpecifiers captures static, re-export and literal dynamic imports only', () => {
  const code = [
    "import x from './a.js';",
    "import './b.js';",
    "export { y } from '../c.js';",
    "const p = import('./d.js');",
    'const q = import(`./e-${z}.js`);',
  ].join('\n');
  const specs = extractSpecifiers(code);
  assert.ok(specs.includes('./a.js'), 'static import from');
  assert.ok(specs.includes('./b.js'), 'side-effect import');
  assert.ok(specs.includes('../c.js'), 're-export');
  assert.ok(specs.includes('./d.js'), 'literal dynamic import');
  assert.ok(!specs.some((s) => s.includes('e-')), 'template dynamic import has no literal specifier');
  const withComments = "// import fake from './fake.js';\n/* import fake2 from './fake2.js'; */\nimport real from './real.js';";
  assert.deepEqual(
    extractSpecifiers(withComments),
    ['./real.js'],
    'imports mentioned in comments must be ignored',
  );
});

test('unit: withinFrozenCap is one-directional (shrinking passes, growing fails)', () => {
  assert.equal(withinFrozenCap(989, 990), true, 'a file slimmed below its frozen count passes');
  assert.equal(withinFrozenCap(990, 990), true, 'an unchanged frozen file passes');
  assert.equal(withinFrozenCap(991, 990), false, 'a file grown past its frozen count fails');
  assert.equal(withinFrozenCap(600, 600), true, 'a new file at the cap passes');
  assert.equal(withinFrozenCap(601, 600), false, 'a new file over the cap fails');

  const msg = formatArchFailure('web/js/example.js:12', 'sample rule', 'split helper', 'AGENT_GUIDES/screens.md');
  assert.ok(msg.includes('web/js/example.js:12') && msg.includes('Rule:') && msg.includes('What to do:') && msg.includes('Guide:'));
});

test('unit: a .ts file is a screen module, and a .ts pure module is held as pure', () => {
  assert.deepEqual(['a.js', 'core/a.ts', 'a-pure.ts', 'a.css', 'a.ts.map'].filter(isScreenModule), ['a.js', 'core/a.ts', 'a-pure.ts']);
  assert.deepEqual(['a-pure.ts', 'a-pure.js', 'a.ts'].filter(isPureModule), ['a-pure.ts', 'a-pure.js']);
});

test('unit: a .ts module that breaks a rule on code is caught once its types are blanked', () => {
  const code = (lines) => codeOfModule('planted-pure.ts', lines.join('\n'));
  const longTyped = code(['export function long(a: number, b?: string): Record<string, number> {', ...Array(130).fill('  a += 1;'), '}']);
  assert.equal(longestJsFunction(longTyped).lines, 132);
  const global = code(['export const title = (e: Event): string => document.title as string;']);
  assert.deepEqual(browserGlobalHits(stripCommentsStrings(global)), { 'document.': 1 });
  const french = code(['export const titre: string = "x";', 'const t = { raison: 1 as number };']);
  assert.equal(countJsFrenchIdentifiers(stripCommentsStrings(french)), 1);
  assert.equal(countJsFrenchProperties(stripCommentsStrings(french)), 1);
  assert.deepEqual(extractSpecifiers(code(["import type { A } from './types.ts';", "import { b } from './b.ts';"])), ['./b.ts']);
});

test('TypeScript under web/ only needs its types removed: no enum, namespace or parameter property', () => {
  for (const source of ['enum A { B }', 'namespace A { export const b = 1; }', 'class A { constructor(private b: number) {} }']) {
    assert.throws(() => codeOfModule('planted.ts', source), source);
  }
  const refused = [];
  for (const f of OWN_WEB_FILES.filter((name) => name.endsWith('.ts'))) {
    try {
      readModule(path.join(WEB_DIR, f));
    } catch (error) {
      refused.push(`web/${f}: ${error.message}`);
    }
  }
  assert.deepEqual(refused, [], formatArchFailure(refused.join('; '), 'the server only removes types', 'write the construct in plain JavaScript with type annotations', 'AGENT_GUIDES/screens.md'));
});

test('web/pwa/ stays JavaScript', () => {
  assert.deepEqual(OWN_WEB_FILES.filter((f) => f.startsWith('pwa/') && f.endsWith('.ts')), []);
});

test('guardrail 1: sw.js MODULES is exactly web/js/**/*.{js,ts} (no missing, ghost or duplicate)', () => {
  const swText = readText(SW_PATH);
  const m = swText.match(/const MODULES\s*=\s*\[(.*?)\];/s);
  assert.ok(m, formatArchFailure('web/pwa/sw.js:1', 'sw.js must declare const MODULES = [...]', 'restore const MODULES = [...] in web/pwa/sw.js', 'AGENT_GUIDES/screens.md'));
  const modules = [...m[1].matchAll(/'([^']+)'/g)].map((x) => x[1]);
  const dups = modules.filter((x, idx) => modules.indexOf(x) !== idx);
  assert.deepEqual(dups, [], formatArchFailure(`web/pwa/sw.js (${dups.join(', ')})`, 'sw.js MODULES must have no duplicate entries', 'remove duplicate entries from MODULES in web/pwa/sw.js', 'AGENT_GUIDES/screens.md'));
  const entryLines = m[1].split('\n').filter((line) => line.trim() !== '');
  const oneLineEach = entryLines.every((line) => (line.match(/'/g) ?? []).length === 2);
  assert.ok(oneLineEach, formatArchFailure('web/pwa/sw.js', 'sw.js MODULES must hold one path per line', 'put each path of MODULES on its own line in web/pwa/sw.js', 'AGENT_GUIDES/screens.md'));
  assert.deepEqual(modules, [...modules].sort(), formatArchFailure('web/pwa/sw.js', 'sw.js MODULES must stay sorted, so that two additions rarely touch the same line', 'sort MODULES in web/pwa/sw.js', 'AGENT_GUIDES/screens.md'));
  const modSet = new Set(modules);
  const diskSet = new Set(JS_FILES);
  const missing = JS_FILES.filter((f) => !modSet.has(f));
  const ghost = modules.filter((f) => !diskSet.has(f));
  assert.deepEqual(missing, [], formatArchFailure(`web/pwa/sw.js (${missing.join(', ')})`, 'every web/js/**/*.js module must be registered in sw.js MODULES', 'add the missing module path(s) to MODULES in web/pwa/sw.js', 'AGENT_GUIDES/screens.md'));
  assert.deepEqual(ghost, [], formatArchFailure(`web/pwa/sw.js (${ghost.join(', ')})`, 'sw.js MODULES must not reference deleted files', 'remove the ghost entry(ies) from MODULES in web/pwa/sw.js', 'AGENT_GUIDES/screens.md'));
});

test('guardrail 2: index.html /static/css links are exactly web/css/*.css', () => {
  const links = [...INDEX_HTML.matchAll(/href="\/static\/css\/([^"]+\.css)"/g)].map((x) => x[1]);
  const dups = links.filter((x, idx) => links.indexOf(x) !== idx);
  assert.deepEqual(dups, [], formatArchFailure(`web/index.html (${dups.join(', ')})`, 'index.html must not duplicate CSS links', 'remove duplicate stylesheet <link> tags from web/index.html', 'AGENT_GUIDES/screens.md'));
  const linkSet = new Set(links);
  const diskSet = new Set(CSS_FILES);
  const broken = links.filter((f) => !diskSet.has(f));
  const orphan = CSS_FILES.filter((f) => !linkSet.has(f));
  assert.deepEqual(broken, [], formatArchFailure(`web/index.html (${broken.join(', ')})`, 'index.html must only link stylesheets present in web/css/', 'remove broken <link> tags or restore the missing CSS file(s)', 'AGENT_GUIDES/screens.md'));
  assert.deepEqual(orphan, [], formatArchFailure(`web/css/ (${orphan.join(', ')})`, 'every web/css/*.css stylesheet must be linked from index.html', 'add <link rel="stylesheet" href="/static/css/..."> in web/index.html', 'AGENT_GUIDES/screens.md'));
});

test('guardrail 3a: every import in web/js/**/*.{js,ts} is relative and resolves to an existing file', () => {
  const bare = [];
  const unresolved = [];
  for (const f of JS_FILES) {
    const abs = path.join(JS_DIR, f);
    for (const spec of extractSpecifiers(readModule(abs))) {
      const resolved = resolveSpecifier(abs, spec);
      if (resolved === null) {
        bare.push(`${f} -> ${spec}`);
      } else if (!existsSync(resolved)) {
        unresolved.push(`${f} -> ${spec} (resolved: ${path.relative(REPO_ROOT, resolved)})`);
      }
    }
  }
  assert.deepEqual(bare, [], formatArchFailure(bare.join('; '), 'bare (non-relative) imports are forbidden in zero-bundler web/', 'use a relative path (./ or ../) for the import specifier', 'AGENT_GUIDES/screens.md'));
  assert.deepEqual(unresolved, [], formatArchFailure(unresolved.join('; '), 'every ES module import must resolve to an existing file', 'fix the import path or restore the target file', 'AGENT_GUIDES/screens.md'));
});

test('guardrail 3b: every web/js/**/*.{js,ts} is referenced by index.html or another one', () => {
  const referenced = new Set(
    [...INDEX_HTML.matchAll(/src="\/static\/js\/([^"]+)"/g)].map((x) => x[1]),
  );
  for (const f of JS_FILES) {
    const abs = path.join(JS_DIR, f);
    for (const spec of extractSpecifiers(readModule(abs))) {
      const resolved = resolveSpecifier(abs, spec);
      if (resolved !== null && resolved.startsWith(JS_DIR + path.sep)) {
        referenced.add(path.relative(JS_DIR, resolved).split(path.sep).join('/'));
      }
    }
  }
  const dead = JS_FILES.filter((f) => !referenced.has(f));
  assert.deepEqual(dead, [], formatArchFailure(dead.join(', '), 'every web/js/**/*.js module must be reachable from index.html', 'import the module where it is used or delete the dead file', 'AGENT_GUIDES/screens.md'));
});

test('guardrail 4a: *-pure.{js,ts} files access no browser global after stripping comments and strings', () => {
  const violations = [];
  for (const f of JS_FILES.filter(isPureModule)) {
    const stripped = stripCommentsStrings(readModule(path.join(JS_DIR, f)));
    for (const [name, count] of Object.entries(browserGlobalHits(stripped))) {
      violations.push(`${f}: ${name} x${count}`);
    }
  }
  assert.deepEqual(violations, [], formatArchFailure(violations.join('; '), '*-pure.js modules must stay DOM-free (no browser globals)', 'move DOM/browser access to the display module and pass plain values into *-pure.js', 'AGENT_GUIDES/screens.md'));
});

test('guardrail 4b: *-pure.{js,ts} files only import pure modules or the frozen allow-list', () => {
  const allowList = new Set([
    'tools.js',
    'core/tools.ts',
    'plan-metering.ts',
    'plans/plan-metering.ts',
  ]);
  const bad = [];
  for (const f of JS_FILES.filter(isPureModule)) {
    const abs = path.join(JS_DIR, f);
    for (const spec of extractSpecifiers(readModule(abs))) {
      const resolved = resolveSpecifier(abs, spec);
      const rel = resolved !== null && resolved.startsWith(JS_DIR + path.sep)
        ? path.relative(JS_DIR, resolved).split(path.sep).join('/')
        : null;
      if (rel === null || !(isPureModule(rel) || allowList.has(rel))) {
        bad.push(`${f} -> ${spec}`);
      }
    }
  }
  assert.deepEqual(bad, [], formatArchFailure(bad.join('; '), '*-pure.js may only import *-pure.js or the frozen allow-list', 'extract pure helpers into a *-pure.js module instead of importing a DOM module', 'AGENT_GUIDES/screens.md'));
});

test('guardrail 5a: index.html has no inline on*= handler and no inline style=', () => {
  const withoutComments = stripHtmlComments(INDEX_HTML);
  const tags = withoutComments.match(/<[^>]+>/g) || [];
  const onHits = tags.filter((t) => /\son[a-zA-Z]+\s*=/.test(t));
  const styleHits = tags.filter((t) => /\sstyle\s*=/.test(t));
  assert.deepEqual(onHits, [], formatArchFailure(`web/index.html (${onHits.join(' ')})`, 'inline on*= event handlers are forbidden in index.html', 'attach event listeners with addEventListener in JS instead of inline attributes', 'AGENT_GUIDES/screens.md'));
  assert.deepEqual(styleHits, [], formatArchFailure(`web/index.html (${styleHits.join(' ')})`, 'inline style= attributes are forbidden in index.html', 'move styles to web/css/*.css using design tokens', 'AGENT_GUIDES/styles.md'));
});

const FROZEN_INNERHTML = {
  'web/js/messages/messages.ts': 2,
};

test('guardrail 5b: .innerHTML/.outerHTML/.insertAdjacentHTML never exceed the frozen counts', () => {
  const violations = [];
  for (const f of JS_FILES) {
    const rel = `web/js/${f}`;
    const stripped = stripCommentsStrings(readModule(path.join(JS_DIR, f)));
    const count = [...stripped.matchAll(/\.(?:innerHTML|outerHTML|insertAdjacentHTML)\b/g)].length;
    const limit = FROZEN_INNERHTML[rel] ?? 0;
    if (!withinFrozenCap(count, limit)) {
      violations.push(`${rel}: ${count} > frozen ${limit}`);
    }
  }
  assert.deepEqual(
    violations,
    [],
    formatArchFailure(
      violations.join('; '),
      'innerHTML/outerHTML/insertAdjacentHTML occurrences must never exceed the frozen counts',
      'build DOM nodes or set textContent instead of raw HTML injection',
      'AGENT_GUIDES/screens.md',
    ),
  );
});

test('guardrail 5c: no module under web/js/ calls setAttribute(\'style\', ...) (CSP style-src self ignores it)', () => {
  const offenders = [];
  for (const f of JS_FILES) {
    const code = stripComments(readModule(path.join(JS_DIR, f)));
    if (/\.setAttribute\(\s*(['"`])style\1/.test(code)) offenders.push(`web/js/${f}`);
  }
  assert.deepEqual(offenders, [], formatArchFailure(offenders.join('; '), 'setAttribute(\'style\', ...) is ignored under the CSP style-src self directive', 'set element.style.setProperty(...) or element.style.cssText instead', 'AGENT_GUIDES/screens.md'));
});

const JS_CAP = 600;
const CSS_CAP = 500;
const FROZEN_AGORA_CSS_LINES = 500;

// Frozen maxima from main 217fbef: shrinking passes without updating this table;
// lower an entry only by refactoring at or below the cap.
const FROZEN_JS_OVER_CAP = {
  'decks/decks-pure.ts': 2433,
  'machines/machines-pure.ts': 1406,
};

const FROZEN_CSS_OVER_CAP = {};

test('guardrail 6: size caps for new files, frozen tables for pre-existing over-cap files', () => {
  assert.deepEqual(
    Object.keys(FROZEN_JS_OVER_CAP),
    [...Object.keys(FROZEN_JS_OVER_CAP)].sort(),
    'FROZEN_JS_OVER_CAP keys must stay sorted',
  );
  assert.deepEqual(
    Object.keys(FROZEN_CSS_OVER_CAP),
    [...Object.keys(FROZEN_CSS_OVER_CAP)].sort(),
    'FROZEN_CSS_OVER_CAP keys must stay sorted',
  );

  const agoraLines = lineCount(readText(AGORA_CSS_PATH));
  assert.ok(
    withinFrozenCap(agoraLines, FROZEN_AGORA_CSS_LINES),
    formatArchFailure(
      `web/odea.css:1 (${agoraLines} lines > ${FROZEN_AGORA_CSS_LINES})`,
      'web/odea.css must not grow past its frozen line cap',
      'move new styles to web/css/<screen>.css',
      'AGENT_GUIDES/screens.md',
    ),
  );

  const jsViolations = [];
  for (const f of JS_FILES) {
    if (f === 'i18n-pure.ts' || f === 'i18n/i18n-pure.ts') continue; // bilingual catalogue, explicitly exempt
    const n = lineCount(readText(path.join(JS_DIR, f)));
    const limit = FROZEN_JS_OVER_CAP[f] ?? JS_CAP;
    if (!withinFrozenCap(n, limit)) {
      jsViolations.push(`web/js/${f}:1 (${n} lines > ${limit} allowed)`);
    }
  }
  assert.deepEqual(
    jsViolations,
    [],
    formatArchFailure(
      jsViolations.join('; '),
      `web/js files must stay at most ${JS_CAP} lines (or their frozen cap)`,
      'split the file into smaller single-responsibility modules instead of raising the frozen cap',
      'AGENT_GUIDES/screens.md',
    ),
  );

  const cssViolations = [];
  for (const f of CSS_FILES) {
    const n = lineCount(readText(path.join(CSS_DIR, f)));
    const limit = FROZEN_CSS_OVER_CAP[f] ?? CSS_CAP;
    if (!withinFrozenCap(n, limit)) {
      cssViolations.push(`web/css/${f}:1 (${n} lines > ${limit} allowed)`);
    }
  }
  assert.deepEqual(
    cssViolations,
    [],
    formatArchFailure(
      cssViolations.join('; '),
      `web/css sheets must stay at most ${CSS_CAP} lines (or their frozen cap)`,
      'split the stylesheet by screen/panel instead of raising the frozen cap',
      'AGENT_GUIDES/screens.md',
    ),
  );
});

function freeSuffixParsingHits(stripped) {
  // Lookbehind keeps non-capturing groups like /^(?:free|trial)$/
  // (whole-word free-plan matching, not suffix parsing) out of the count.
  let count = [...stripped.matchAll(/\/[^/\n]*(?<!\?)[:\-]free[^/\n]*\//g)].length;
  count += [...stripped.matchAll(/\.(?:endsWith|includes)\(\s*['"]([:\-]free)['"]\s*\)/g)].length;
  return count;
}

test('unit: freeSuffixParsingHits catches :free/-free parsing but not class names, attributes or comments', () => {
  const hit = (src) => freeSuffixParsingHits(stripComments(src));
  assert.equal(hit('const a = /(?::free|-free)\\b/i;'), 1, 'regex literal with :free or -free is caught');
  assert.equal(hit("if (/-free$/i.test(seg)) return seg.replace(/-free$/i, '');"), 2, 'test + replace regex literals both count');
  assert.equal(hit("if (m.endsWith(':free')) return true;"), 1, ".endsWith(':free') is caught");
  assert.equal(hit("if (m.includes('-free')) return true;"), 1, ".includes('-free') is caught");
  assert.equal(hit("// if (m.endsWith(':free')) return /-free$/;"), 0, 'mentions in comments are ignored');
  assert.equal(hit("h('input', { 'data-poll-free': true });"), 0, 'data-poll-free attribute is not parsing');
  assert.equal(hit("h('div', { class: 'pt-free' });"), 0, 'pt-free class name is not parsing');
  assert.equal(hit("const tier = c.billingTier === 'free' ? 'is-free' : '';"), 0, 'is-free class name is not parsing');
  assert.equal(hit('/* DOM-free pure logic */'), 0, 'DOM-free in a comment is ignored');
  assert.equal(hit('const FREE_PLAN_RE = /^(?:free|trial|gratuit|essai)$/i;'), 0, 'whole-word free-plan matching is not suffix parsing');
});

const FROZEN_FREE_SUFFIX_PARSING = {
  'web/js/participants/model-pure.ts': 2,
};

test('guardrail 7: :free/-free suffix parsing never exceeds the frozen counts', () => {
  assert.deepEqual(
    Object.keys(FROZEN_FREE_SUFFIX_PARSING),
    [...Object.keys(FROZEN_FREE_SUFFIX_PARSING)].sort(),
    'FROZEN_FREE_SUFFIX_PARSING keys must stay sorted',
  );
  const violations = [];
  for (const f of JS_FILES) {
    const rel = `web/js/${f}`;
    const count = freeSuffixParsingHits(stripComments(readModule(path.join(JS_DIR, f))));
    const limit = FROZEN_FREE_SUFFIX_PARSING[rel] ?? 0;
    if (!withinFrozenCap(count, limit)) {
      violations.push(`${rel}: ${count} > frozen ${limit}`);
    }
  }
  assert.deepEqual(
    violations,
    [],
    formatArchFailure(
      violations.join('; '),
      ':free/-free suffix parsing must never exceed the frozen counts',
      'read explicit plan metadata from model-pure.js instead of parsing :free/-free suffixes',
      'AGENT_GUIDES/axioms.md#the-model',
    ),
  );
});

test('guardrail 8: every web/js/**/*-pure.ts module is typechecked under tsconfig.check.json', () => {
  const tsconfig = JSON.parse(readText(path.join(TEST_DIR, 'tsconfig.check.json')));
  assert.deepEqual(
    tsconfig.include,
    ['../../web/js/**/*-pure.ts'],
    'tsconfig.check.json must check every pure module through ../../web/js/**/*-pure.ts',
  );
  assert.deepEqual(
    tsconfig.files,
    ['./types/pure-globals.d.ts'],
    'tsconfig.check.json files must hold only ./types/pure-globals.d.ts',
  );
  assert.ok(!existsSync(path.join(TEST_DIR, 'types', 'api.d.ts')), 'tests/front/types/api.d.ts must stay deleted');
  const pureGlobals = readText(path.join(TEST_DIR, 'types', 'pure-globals.d.ts'));
  assert.ok(!/\bexport\b/.test(pureGlobals), 'tests/front/types/pure-globals.d.ts must contain no export');
  const pureFiles = JS_FILES.filter(isPureModule);
  const unchecked = pureFiles.filter((f) => f.endsWith('.js') && !readText(path.join(JS_DIR, f)).match(/^\/\/ @ts-check/m));
  assert.deepEqual(
    unchecked,
    [],
    `pure modules without // @ts-check on line 1: ${unchecked.join(', ')}`,
  );
});

test('guardrail 9: no import cycle between *-pure.js modules', () => {
  const pureFiles = JS_FILES.filter(isPureModule);
  const pureSet = new Set(pureFiles);
  const importsOf = (f) => {
    const abs = path.join(JS_DIR, f);
    const deps = new Set();
    for (const spec of extractSpecifiers(readModule(abs))) {
      const resolved = resolveSpecifier(abs, spec);
      if (resolved !== null && resolved.startsWith(JS_DIR + path.sep)) {
        const rel = path.relative(JS_DIR, resolved).split(path.sep).join('/');
        if (pureSet.has(rel)) deps.add(rel);
      }
    }
    return [...deps].sort();
  };
  const graph = new Map(pureFiles.map((f) => [f, importsOf(f)]));
  const cycles = [];
  const walk = (node, trail) => {
    for (const dep of graph.get(node) || []) {
      if (trail.includes(dep)) {
        cycles.push([...trail.slice(trail.indexOf(dep)), dep].join(' -> '));
      } else if (trail.length < pureFiles.length) {
        walk(dep, [...trail, dep]);
      }
    }
  };
  for (const f of pureFiles) walk(f, [f]);
  assert.deepEqual(
    cycles,
    [],
    formatArchFailure(
      [...new Set(cycles)].join(' ; '),
      '*-pure.js modules must have no import cycles',
      'move shared helpers into the lower module or extract a small shared *-pure.js module',
      'AGENT_GUIDES/screens.md',
    ),
  );
});

const JS_FUNCTION_CAP = 120;

function longestJsFunction(src) {
  const cleaned = stripCode(src, false, true);
  const n = cleaned.length;
  const lineOf = new Int32Array(n + 1);
  let curLine = 1;
  for (let k = 0; k < n; k += 1) {
    lineOf[k] = curLine;
    if (cleaned[k] === '\n') curLine += 1;
  }
  lineOf[n] = curLine;

  function matchBrace(openIdx) {
    let depth = 1;
    let j = openIdx + 1;
    while (j < n && depth > 0) {
      if (cleaned[j] === '{') depth += 1;
      else if (cleaned[j] === '}') depth -= 1;
      j += 1;
    }
    return depth === 0 ? j - 1 : -1;
  }

  let best = { name: '', startLine: 0, lines: 0 };
  const seenOpen = new Set();

  const fnRe = /\bfunction\s*\*?\s*([A-Za-z_$][\w$]*)?\s*\(/g;
  let m;
  while ((m = fnRe.exec(cleaned)) !== null) {
    let depth = 1;
    let j = m.index + m[0].length;
    while (j < n && depth > 0) {
      if (cleaned[j] === '(') depth += 1;
      else if (cleaned[j] === ')') depth -= 1;
      j += 1;
    }
    if (depth !== 0) continue;
    while (j < n && /\s/.test(cleaned[j])) j += 1;
    if (cleaned[j] === '{') {
      seenOpen.add(j);
      const closeIdx = matchBrace(j);
      if (closeIdx !== -1) {
        const startLine = lineOf[m.index];
        const span = lineOf[closeIdx] - startLine + 1;
        if (span > best.lines) {
          best = { name: m[1] || '<anonymous>', startLine, lines: span };
        }
      }
    }
  }

  const arrowRe = /=>\s*\{/g;
  while ((m = arrowRe.exec(cleaned)) !== null) {
    const openIdx = m.index + m[0].length - 1;
    if (seenOpen.has(openIdx)) continue;
    seenOpen.add(openIdx);
    const closeIdx = matchBrace(openIdx);
    if (closeIdx !== -1) {
      const startLine = lineOf[m.index];
      const span = lineOf[closeIdx] - startLine + 1;
      if (span > best.lines) {
        best = { name: '<arrow>', startLine, lines: span };
      }
    }
  }

  // In valid JS, ident(...) { is either a control-flow keyword, a function
  // declaration (handled above), or a shorthand object/class method.
  const controlKeywords = new Set(['if', 'for', 'while', 'switch', 'catch', 'with', 'function']);
  const methodRe = /(?:^|[\n{;,])[ \t\r\f\v]*(?:(?:static|async|get|set)\s+)*(?:\*\s*)?([A-Za-z_$][\w$]*)\s*\(/g;
  while ((m = methodRe.exec(cleaned)) !== null) {
    const name = m[1];
    if (controlKeywords.has(name)) continue;
    let depth = 1;
    let j = m.index + m[0].length;
    while (j < n && depth > 0) {
      if (cleaned[j] === '(') depth += 1;
      else if (cleaned[j] === ')') depth -= 1;
      j += 1;
    }
    if (depth !== 0) continue;
    while (j < n && /\s/.test(cleaned[j])) j += 1;
    if (cleaned[j] === '{' && !seenOpen.has(j)) {
      seenOpen.add(j);
      const closeIdx = matchBrace(j);
      if (closeIdx !== -1) {
        const nameIdx = cleaned.indexOf(name, m.index);
        const startLine = lineOf[nameIdx >= 0 ? nameIdx : m.index];
        const span = lineOf[closeIdx] - startLine + 1;
        if (span > best.lines) {
          best = { name, startLine, lines: span };
        }
      }
    }
  }
  return best;
}

function importCycleEdgeCounts(graph) {
  let index = 0;
  const stack = [];
  const onStack = new Set();
  const indices = new Map();
  const lowlink = new Map();
  const sccs = [];

  function strongconnect(v) {
    indices.set(v, index);
    lowlink.set(v, index);
    index += 1;
    stack.push(v);
    onStack.add(v);
    for (const w of graph.get(v) || []) {
      if (!indices.has(w)) {
        strongconnect(w);
        lowlink.set(v, Math.min(lowlink.get(v), lowlink.get(w)));
      } else if (onStack.has(w)) {
        lowlink.set(v, Math.min(lowlink.get(v), indices.get(w)));
      }
    }
    if (lowlink.get(v) === indices.get(v)) {
      const scc = [];
      let w;
      do {
        w = stack.pop();
        onStack.delete(w);
        scc.push(w);
      } while (w !== v);
      if (scc.length > 1 || (graph.get(v) || []).includes(v)) {
        sccs.push(scc);
      }
    }
  }

  for (const node of graph.keys()) {
    if (!indices.has(node)) strongconnect(node);
  }

  const counts = new Map();
  for (const scc of sccs) {
    const sccSet = new Set(scc);
    for (const node of scc) {
      const backEdges = (graph.get(node) || []).filter((dep) => sccSet.has(dep)).length;
      if (backEdges > 0) counts.set(node, backEdges);
    }
  }
  return counts;
}

// Must stay aligned with Go's frenchIdentifierWords in
// server/internal/architecture_ceilings_test.go.
const FRENCH_IDENTIFIER_WORDS = new Set([
  'accueil', 'actif', 'actifs', 'afficher', 'ajout', 'ajouter',
  'alerte', 'alertes', 'ancien', 'ancienne', 'annuler', 'apercu',
  'appel', 'appels', 'attente', 'aucun', 'aucune', 'auteur',
  'autres', 'avec',
  'bascule', 'basculer', 'besoin', 'bienvenue', 'blocs',
  'boite', 'bordure', 'bouton', 'boutons', 'brouillon', 'brouillons',
  'cacher', 'cadre', 'calculer', 'carte', 'cartes', 'categorie',
  'champ', 'champs', 'charger', 'chargement', 'chemin', 'chemins',
  'chercher', 'choix', 'cible', 'cibles', 'cle', 'cles',
  'clore', 'cloture', 'colonne', 'colonnes', 'commande', 'commandes',
  'compte', 'comptes', 'connecte', 'connecteur', 'connecteurs',
  'connexion', 'contenu', 'contenus', 'couleur', 'couleurs',
  'courant', 'courriel', 'cout', 'couts', 'creer', 'critere', 'criteres',
  'debut', 'decalage', 'deconnexion', 'defaut', 'defiler', 'defilement',
  'delai', 'demande', 'demandes', 'demander', 'demarrage', 'demarrer',
  'depasse', 'deplacer', 'depot', 'depots', 'dernier', 'derniere',
  'destinataire', 'destinataires', 'deverrouiller', 'disponible', 'disponibles',
  'donnee', 'donnees', 'dossiers', 'droit', 'droits', 'duree',
  'echec', 'echecs', 'ecran', 'ecrans', 'ecrire', 'ecriture',
  'effacer', 'emetteur', 'emplacement', 'enregistrer', 'entree', 'entrees',
  'envoyer', 'envoi', 'epingle', 'epingler', 'equipe', 'equipes',
  'erreur', 'erreurs', 'espace', 'espaces', 'essai', 'etat', 'etats',
  'etiquette', 'etiquettes', 'evenement', 'evenements', 'expediteur',
  'fenetre', 'fenetres', 'ferme', 'fermer', 'fermeture', 'feuille',
  'fiche', 'fiches', 'fichier', 'fichiers', 'fil', 'fils',
  'filtre', 'filtres', 'filtrer', 'fleche', 'formulaire',
  'fournisseur', 'fournisseurs',
  'garder', 'gauche', 'generer', 'gestion', 'grille',
  'groupe', 'groupes', 'grouper', 'guichet',
  'hauteur', 'heure', 'heures', 'historique', 'hors', 'hote', 'hotes',
  'humain', 'humains',
  'icone', 'icones', 'identifiant', 'identifiants', 'identite', 'identites',
  'inconnu', 'inconnue', 'initialiser', 'inscrire', 'interdit',
  'jauge', 'jauges', 'jeton', 'jetons', 'joindre', 'jour', 'jours',
  'lancement', 'lancer', 'langue', 'langues', 'largeur',
  'lecteur', 'lecture', 'legende', 'libelle', 'libelles',
  'liens', 'ligne', 'lignes', 'limite', 'limites', 'lire',
  'liste', 'listes', 'lister', 'livraison', 'livrer',
  'marge', 'marquer', 'marqueur', 'masquer',
  'membre', 'membres', 'memoire', 'mesure', 'mesurer',
  'metrique', 'metriques', 'mettre', 'milieu', 'modele', 'modeles',
  'mois', 'montrer', 'mots',
  'naviguer', 'nettoyer', 'niveau', 'niveaux', 'noeud', 'noeuds',
  'nom', 'noms', 'nombre', 'nonlu', 'nonlus', 'nouveau', 'nouvelle',
  'numero',
  'objet', 'objets', 'obtenir', 'onglet', 'onglets', 'ordre',
  'outil', 'outils', 'ouvert', 'ouverte', 'ouverts', 'ouvrir',
  'panneau', 'panneaux', 'paquet', 'parametre', 'parametres',
  'partage', 'partager', 'partages', 'passerelle', 'periode', 'permis',
  'personne', 'personnes', 'plafond', 'plafonds', 'plage',
  'poids', 'portee', 'poste', 'postes', 'precedente', 'prefixe',
  'premier', 'premiere', 'preuve', 'priorite', 'prive', 'privee',
  'prochain', 'prochaine', 'profil', 'profils', 'projet', 'projets',
  'publier', 'puce', 'puces',
  'quitter',
  'rafraichir', 'raison', 'raisons', 'rappel', 'rappels',
  'recevoir', 'recherche', 'rechercher', 'recu', 'recus',
  'reduire', 'reduit', 'refus', 'refuser', 'reglage', 'reglages',
  'regle', 'regles', 'rejoindre', 'relais', 'releve', 'releves',
  'remarque', 'remarques', 'remplacer', 'rendu', 'renommer', 'renvoyer',
  'repertoire', 'repondre', 'reponse', 'reponses', 'reprendre',
  'requete', 'requetes', 'reseau', 'restant', 'restants', 'restaurer',
  'resultat', 'resultats', 'retirer', 'retour', 'reussi',
  'reveil', 'reveils', 'reveiller', 'revoquer', 'ruban',
  'saisie', 'saisir', 'sauvegarde', 'sauvegarder',
  'seconde', 'secondes', 'selectionner', 'semaine', 'separateur',
  'serveur', 'serveurs', 'seuil', 'seuils', 'sigle', 'signe', 'signes',
  'silencieux', 'sombre', 'sommaire', 'sortie', 'sourdine', 'sous',
  'statut', 'statuts', 'suivant', 'suivante', 'suivi', 'suivre',
  'sujet', 'sujets', 'supprimer', 'systeme',
  'tache', 'taches', 'taille', 'teinte', 'teintes',
  'telecharger', 'telechargement', 'telemetrie', 'temps', 'terminer',
  'texte', 'textes', 'tiroir', 'titre', 'titres', 'toile',
  'touche', 'touches', 'tous', 'tout', 'toutes', 'traduire',
  'traduction', 'traiter', 'travail', 'travaille', 'travailler',
  'trier', 'trouver', 'tuile', 'tuiles',
  'unite', 'unites', 'utilisateur', 'utilisateurs',
  'valeur', 'valeurs', 'valide', 'valider', 'veille', 'verifier',
  'verrou', 'verrouiller', 'vide', 'vider', 'visibilite',
  'visionneuse', 'visite', 'voir', 'voisinage', 'volet', 'volets',
  'vue', 'vues',
]);

function splitIdentifierWords(ident) {
  const words = [];
  for (const part of ident.split('_')) {
    if (!part) continue;
    let start = 0;
    for (let i = 1; i < part.length; i += 1) {
      const prevLower = part[i - 1] >= 'a' && part[i - 1] <= 'z';
      const curUpper = part[i] >= 'A' && part[i] <= 'Z';
      const prevUpper = part[i - 1] >= 'A' && part[i - 1] <= 'Z';
      const nextLower = i + 1 < part.length && part[i + 1] >= 'a' && part[i + 1] <= 'z';
      if ((prevLower && curUpper) || (prevUpper && curUpper && nextLower)) {
        words.push(part.slice(start, i).toLowerCase());
        start = i;
      }
    }
    words.push(part.slice(start).toLowerCase());
  }
  return words;
}

function isFrenchIdentifier(name) {
  if (!name || name === '_') return false;
  if (/[^\x00-\x7F]/.test(name)) return true;
  return splitIdentifierWords(name).some((w) => FRENCH_IDENTIFIER_WORDS.has(w));
}

function countJsFrenchIdentifiers(stripped) {
  const declRe = /\b(?:function\s*\*?|const|let|var|class)\s+([A-Za-z_$\u00C0-\u024F][\w$\u00C0-\u024F]*)/g;
  let count = 0;
  let m;
  while ((m = declRe.exec(stripped)) !== null) {
    if (isFrenchIdentifier(m[1])) count += 1;
  }
  return count;
}

test('unit: longestJsFunction measures declared, arrow and shorthand methods accurately and ignores control flow', () => {
  const src = [
    'if (true) {',
    '  for (let i = 0; i < 3; i += 1) {',
    '    console.log(i);',
    '  }',
    '}',
    '/* multi',
    '   line',
    '   comment */',
    'export function longFn(x) {',
    '  const s = `a',
    '  b`;',
    '  return x + s;',
    '}',
    'const obj = {',
    '  async renderItem(a) {',
    '    const x = 1;',
    '    const y = 2;',
    '    const z = 3;',
    '    return a + x + y + z;',
    '  },',
    '};',
  ].join('\n');
  assert.deepEqual(longestJsFunction(src), { name: 'renderItem', startLine: 15, lines: 6 });

  const blankBlock = `${' '.repeat(400)}\n`.repeat(80);
  const spaced = `${blankBlock}class C {\n  static async *gen(a) {\n    yield a;\n  }\n}\nconst o = { short(x) { return x; } };\n`;
  assert.deepEqual(longestJsFunction(spaced), { name: 'gen', startLine: 82, lines: 3 });
});

test('unit: importCycleEdgeCounts returns 0 for acyclic graphs and intra-SCC edge counts for cycles', () => {
  const acyclic = new Map([['a.js', ['b.js']], ['b.js', ['c.js']], ['c.js', []]]);
  assert.equal(importCycleEdgeCounts(acyclic).size, 0);

  const cyclic = new Map([
    ['a.js', ['b.js', 'leaf.js']],
    ['b.js', ['a.js']],
    ['leaf.js', []],
    ['self.js', ['self.js']],
  ]);
  const counts = importCycleEdgeCounts(cyclic);
  assert.equal(counts.get('a.js'), 1);
  assert.equal(counts.get('b.js'), 1);
  assert.equal(counts.get('leaf.js'), undefined);
  assert.equal(counts.get('self.js'), 1);
});

test('unit: countJsFrenchIdentifiers catches French declarations and ignores English, comments, strings and wire fields', () => {
  const sample = [
    '// const titre = "raison";',
    'const title = "bonjour texte";',
    'const sansSerif = 1;',
    'const pourOver = 2;',
    'const dossierId = 3;',
    'const tableauName = 4;',
    'const versB = ev.raison;',
    'function loadDepots() {}',
    'const pxByUnite = 1;',
    'let état = 0;',
  ].join('\n');
  assert.equal(countJsFrenchIdentifiers(stripCommentsStrings(sample)), 3);
});

const ARCHITECTURE_CEILINGS = JSON.parse(readText(CEILINGS_PATH));

test('guardrail 10: JS function length never exceeds 120 lines', () => {
  const violations = [];
  for (const f of JS_FILES) {
    const best = longestJsFunction(readModule(path.join(JS_DIR, f)));
    if (!withinFrozenCap(best.lines, JS_FUNCTION_CAP)) {
      violations.push(`${f}:${best.startLine} ${best.name} (${best.lines} lines > ${JS_FUNCTION_CAP} allowed)`);
    }
  }
  assert.deepEqual(
    violations,
    [],
    formatArchFailure(
      violations.join('; '),
      `JS functions must stay at most ${JS_FUNCTION_CAP} lines`,
      'extract smaller single-purpose functions',
      'AGENT_GUIDES/axioms.md#the-code',
    ),
  );
});

function javaScriptModuleCounts(names) {
  const counts = {};
  for (const name of names.filter((n) => n.endsWith('.js'))) {
    const folder = path.posix.dirname(name);
    counts[folder] = (counts[folder] ?? 0) + 1;
  }
  return counts;
}

test('guardrail: the .js files of web/js/ only decrease: a new module is .ts', () => {
  const drift = ceilingDrift(javaScriptModuleCounts(JS_FILES), ARCHITECTURE_CEILINGS.js_modules);
  assert.deepEqual(
    drift,
    [],
    formatArchFailure(
      drift.join('; '),
      'the .js files of web/js/ only decrease, folder by folder',
      'write the new module as .ts; after a conversion or a deletion, lower the count in architecture-ceilings.json',
      'AGENT_GUIDES/screens.md',
    ),
  );
});

test('unit: a new .js module is refused, a new .ts module is not', () => {
  const frozen = javaScriptModuleCounts(['app.js', 'core/a.js']);
  assert.deepEqual(ceilingDrift(javaScriptModuleCounts(['app.js', 'core/a.js', 'core/b.ts']), frozen), []);
  assert.deepEqual(ceilingDrift(javaScriptModuleCounts(['app.js', 'core/a.js', 'core/b.js']), frozen), ['core: 2 > ceiling 1']);
  assert.deepEqual(ceilingDrift(javaScriptModuleCounts(['app.js']), frozen), ['core: 0 < ceiling 1, lower the ceiling to 0']);
});

test('guardrail: no .js files remain under web/js/', () => {
  const remaining = JS_FILES.filter((f) => f.endsWith('.js'));
  assert.deepEqual(
    remaining,
    [],
    formatArchFailure(
      remaining.join(', '),
      'all modules under web/js/ must be TypeScript (.ts)',
      'convert any .js module to .ts; the .js door is closed',
      'AGENT_GUIDES/screens.md',
    ),
  );
});

test('unit: a .js module in any new subfolder under web/js/ is refused', () => {
  assert.deepEqual(ceilingDrift(javaScriptModuleCounts(['newfolder/a.js']), {}), ['newfolder: 1 > ceiling 0']);
  assert.deepEqual(ceilingDrift(javaScriptModuleCounts(['newfolder/a.ts']), {}), []);
});

test('guardrail 11: JS import cycles never exceed the per-file frozen intra-cycle edge ceilings', () => {
  const frozen = ARCHITECTURE_CEILINGS.import_cycle_edges;
  assert.deepEqual(
    Object.keys(frozen),
    [...Object.keys(frozen)].sort(),
    'architecture-ceilings.json import_cycle_edges keys must stay sorted',
  );
  const jsSet = new Set(JS_FILES);
  const graph = new Map();
  for (const f of JS_FILES) {
    const abs = path.join(JS_DIR, f);
    const deps = new Set();
    for (const spec of extractSpecifiers(readModule(abs))) {
      const resolved = resolveSpecifier(abs, spec);
      if (resolved !== null && resolved.startsWith(JS_DIR + path.sep)) {
        const rel = path.relative(JS_DIR, resolved).split(path.sep).join('/');
        if (jsSet.has(rel)) deps.add(rel);
      }
    }
    graph.set(f, [...deps].sort());
  }
  const counts = importCycleEdgeCounts(graph);
  const violations = [];
  for (const f of JS_FILES) {
    const actual = counts.get(f) ?? 0;
    const limit = frozen[f] ?? 0;
    if (!withinFrozenCap(actual, limit)) {
      violations.push(`${f}: ${actual} intra-cycle import(s) > ${limit} allowed`);
    }
  }
  assert.deepEqual(
    violations,
    [],
    formatArchFailure(
      violations.join('; '),
      'JS import cycles must not exceed the frozen per-file ceilings (new files must have 0)',
      'break the cycle by extracting shared functions into a lower module',
      'AGENT_GUIDES/screens.md',
    ),
  );
});

test('guardrail 12: JS French identifier declarations never exceed the per-file frozen ceilings', () => {
  const frozen = ARCHITECTURE_CEILINGS.french_identifiers;
  assert.deepEqual(
    Object.keys(frozen),
    [...Object.keys(frozen)].sort(),
    'architecture-ceilings.json french_identifiers keys must stay sorted',
  );
  const violations = [];
  for (const f of OWN_JS_FILES) {
    const count = countJsFrenchIdentifiers(stripCommentsStrings(readModule(path.join(WEB_DIR, f))));
    const limit = frozen[f] ?? 0;
    if (!withinFrozenCap(count, limit)) {
      violations.push(`${f}: ${count} French identifier(s) > ${limit} allowed`);
    }
  }
  assert.deepEqual(
    violations,
    [],
    formatArchFailure(
      violations.join('; '),
      'all JS identifiers under web/ must be in English (new files must have 0 French identifiers)',
      'rename the French identifier(s) to English',
      'AGENT_GUIDES/interface-texts.md',
    ),
  );
});

// Exclude method calls (.touches()): those are APIs, not property names.
function countJsFrenchProperties(stripped) {
  let count = 0;
  for (const m of stripped.matchAll(/\.\s*([A-Za-z_$][\w$]*)\b(?!\s*\()/g)) {
    if (isFrenchIdentifier(m[1])) count += 1;
  }
  for (const m of stripped.matchAll(/[{,]\s*([A-Za-z_$][\w$]*)\s*:(?!:)/g)) {
    if (isFrenchIdentifier(m[1])) count += 1;
  }
  return count;
}

test('guardrail 12b: French property names under web/ match the per-file ceilings exactly: a ceiling only goes down', () => {
  const frozen = ARCHITECTURE_CEILINGS.french_properties;
  assert.deepEqual(
    Object.keys(frozen),
    [...Object.keys(frozen)].sort(),
    'architecture-ceilings.json french_properties keys must stay sorted',
  );
  const violations = [];
  for (const f of OWN_JS_FILES) {
    const count = countJsFrenchProperties(stripCommentsStrings(readModule(path.join(WEB_DIR, f))));
    const limit = frozen[f] ?? 0;
    if (count > limit) violations.push(`${f}: ${count} French property name(s) > ${limit} allowed`);
    // A ceiling above the count lets a French name in later without a new violation: lower it.
    if (count < limit) violations.push(`${f}: ${count} French property name(s) < ceiling ${limit}: lower the ceiling`);
  }
  for (const f of Object.keys(frozen)) {
    if (!OWN_JS_FILES.includes(f)) violations.push(`${f}: ceiling for a file that does not exist`);
  }
  assert.deepEqual(
    violations,
    [],
    formatArchFailure(
      violations.join('; '),
      'property names are the wire vocabulary of the screens: new code uses English names (new files must have 0)',
      'rename the property, or lower its file ceiling to the new count',
      'AGENT_GUIDES/interface-texts.md',
    ),
  );
});

function fileNameIsFrench(segment) {
  return segment.replace(/\.[^.]*$/, '').split(/[-_.]/).some((word) => isFrenchIdentifier(word));
}

test('guardrail 12c: no French file or folder name under web/ (vendor excluded): new files are English', () => {
  const violations = OWN_WEB_FILES.filter((f) => f.split('/').some((seg) => fileNameIsFrench(seg)));
  assert.deepEqual(
    violations,
    [],
    formatArchFailure(
      violations.join('; '),
      'file and folder names under web/ are English (old connectors read the published paths, which keep their names)',
      'rename the file, its imports, web/pwa/sw.js and every reference',
      'AGENT_GUIDES/interface-texts.md',
    ),
  );
});

const CSS_ORDER_PAIRS = [
  ['palette-tokens-dark.css', 'palette-tokens-light.css'],
  ['palette-tokens-light.css', 'network-tokens-dark.css'],
  ['network-tokens-dark.css', 'network-tokens-light.css'],
  ['network-tokens-light.css', 'shell-nav.css'],
  ['shell-nav.css', 'halo.css'],
  ['halo.css', 'network-view-tokens.css'],
  ['halo.css', 'header-widgets.css'],
  ['header-widgets.css', 'thread-extras.css'],
  ['thread-extras.css', 'palette-variants.css'],
  ['palette-variants.css', 'palette-editorial.css'],
  ['palette-editorial.css', 'thread-participants.css'],
  ['thread-participants.css', 'thread-wakeups.css'],
  ['thread-wakeups.css', 'thread-messages.css'],
  ['thread-messages.css', 'thread-documents.css'],
  ['thread-documents.css', 'thread-shell.css'],
  ['thread-shell.css', 'for-you.css'],
  ['for-you.css', 'composer.css'],
  ['composer.css', 'account-cards.css'],
  ['account-cards.css', 'team-sharing.css'],
  ['team-sharing.css', 'people.css'],
  ['team-sharing.css', 'machines.css'],
  ['team-sharing.css', 'subscriptions.css'],
  ['documents-layer.css', 'decks-screen.css'],
  ['decks-screen.css', 'decks-reading.css'],
  ['decks-reading.css', 'decks-margin.css'],
  ['decks-margin.css', 'decks-changes.css'],
  ['decks-margin.css', 'unified-document.css'],
  ['thread-right-column.css', 'thread-rail-docs.css'],
  ['repositories.css', 'repositories-detail.css'],
  ['repositories-detail.css', 'repositories-governance.css'],
  ['plans-header.css', 'plans-ribbon.css'],
  ['plans-ribbon.css', 'plans-popover.css'],
  ['people.css', 'people-panels.css'],
  ['network-view.css', 'network-mobile.css'],
  ['network-mobile.css', 'network-cockpit.css'],
];

function stripCssComments(src) {
  let out = '';
  let pos = 0;
  for (;;) {
    const start = src.indexOf('/*', pos);
    if (start === -1) {
      out += src.slice(pos);
      break;
    }
    out += src.slice(pos, start);
    const end = src.indexOf('*/', start + 2);
    if (end === -1) break;
    pos = end + 2;
  }
  return out;
}

test('guardrail 13: CSS cascade order in web/index.html is preserved', () => {
  const html = stripHtmlComments(readText(INDEX_PATH));
  const agoraPos = html.indexOf('/static/odea.css');
  assert.ok(agoraPos >= 0, 'web/index.html must link /static/odea.css');
  const posBySheet = new Map();
  for (const sheet of CSS_FILES) {
    const pos = html.indexOf(`/static/css/${sheet}`);
    assert.ok(pos > agoraPos, `web/css/${sheet} must be linked after /static/odea.css`);
    posBySheet.set(sheet, pos);
  }
  const violations = [];
  for (const [before, after] of CSS_ORDER_PAIRS) {
    const bPos = posBySheet.get(before);
    const aPos = posBySheet.get(after);
    if (bPos === undefined || aPos === undefined || !(bPos < aPos)) {
      violations.push(`${before} must precede ${after}`);
    }
  }
  assert.deepEqual(
    violations,
    [],
    formatArchFailure(
      violations.join('; '),
      'CSS <link> cascade order in web/index.html must stay intact',
      'restore the <link> order in web/index.html',
      'AGENT_GUIDES/styles.md',
    ),
  );
});

test('guardrail 14: all CSS stylesheets have balanced braces', () => {
  const targets = [
    { name: 'odea.css', content: readText(AGORA_CSS_PATH) },
    ...CSS_FILES.map((f) => ({ name: `css/${f}`, content: readText(path.join(CSS_DIR, f)) })),
  ];
  const violations = [];
  for (const { name, content } of targets) {
    const cleaned = stripCssComments(content);
    let opens = 0;
    let closes = 0;
    for (let i = 0; i < cleaned.length; i += 1) {
      if (cleaned[i] === '{') opens += 1;
      else if (cleaned[i] === '}') closes += 1;
    }
    if (opens !== closes) {
      violations.push(`${name}: ${opens} '{' vs ${closes} '}'`);
    }
  }
  assert.deepEqual(
    violations,
    [],
    formatArchFailure(
      violations.join('; '),
      'every CSS stylesheet must have balanced curly braces',
      'fix the unmatched { or } in the reported stylesheet',
      'AGENT_GUIDES/styles.md',
    ),
  );
});

function testFsAccessCount(src) {
  const noComments = stripComments(src);
  const codeOnly = stripCommentsStrings(src);
  const specRe = /['"](?:node:)?fs(?:\/promises)?['"]/g;
  const callRe = /\b(?:createRequire|getBuiltinModule|readFileSync|readFile|readdirSync|readdir|existsSync|statSync|lstatSync|accessSync|openSync|createReadStream|cpSync|mkdtempSync|writeFileSync|rmSync)\b/g;
  return [...noComments.matchAll(specRe)].length + [...codeOnly.matchAll(callRe)].length;
}

test('unit: testFsAccessCount detects all fs import forms, createRequire and fs calls while ignoring comments', () => {
  const modFs = `'${'node:'}fs'`;
  const modPromises = `'${'node:'}fs/promises'`;
  const modBare = `'${'f'}s'`;
  const reqFn = `create${'Require'}`;
  const readFn = `read${'FileSync'}`;
  const sample = [
    `// import fs from ${modFs}; ${readFn}('x');`,
    `/* await import(${modPromises}); */`,
    `import fs from ${modFs};`,
    `import * as fsp from ${modPromises};`,
    `import ${modBare};`,
    `const p = import(${modFs});`,
    `const req = ${reqFn}(import.meta.url);`,
    `req(${modBare}).${readFn}('x');`,
  ].join('\n');
  assert.equal(testFsAccessCount(sample), 7);
});

const FROZEN_TEST_FS_ACCESS = {
  'tests/front/architecture.test.mjs': 8,
  'tests/front/attachments/capsule-attachment.test.mjs': 3,
  'tests/front/core/null-text.test.mjs': 5,
  'tests/front/core/tool-catalog-propagation.test.mjs': 11,
  'tests/front/decks/decks-screen-source.mjs': 3,
  'tests/front/front-typecheck-config.test.mjs': 10,
  'tests/front/helper-imports.test.mjs': 6,
  'tests/front/i18n/language-and-catalogs.test.mjs': 12,
  'tests/front/network/network-g5-golden.test.mjs': 5,
  'tests/front/plans/subscription-models.test.mjs': 3,
  'tests/front/shell/install-page.test.mjs': 7,
  'tests/front/shell/lazy-screen-routes.test.mjs': 3,
  'tests/front/shell/screens.test.mjs': 7,
  'tests/front/shell/service-worker-shell-cache.test.mjs': 3,
  'tests/front/shell/theme.test.mjs': 25,
  'tests/front/typed-rows.test.mjs': 4,
  'tests/front/wakeups/wakeup-scheduling-rules.test.mjs': 3,
  'tests/front/web-contract.test.mjs': 7,
};

test('guardrail 15: tests/front/ files never read source text beyond the frozen fs-access table', () => {
  assert.deepEqual(
    Object.keys(FROZEN_TEST_FS_ACCESS),
    [...Object.keys(FROZEN_TEST_FS_ACCESS)].sort(),
    'FROZEN_TEST_FS_ACCESS keys must stay sorted',
  );
  const testFiles = [
    ...walkWithExt(TEST_DIR, '.mjs'),
    ...walkWithExt(TEST_DIR, '.js'),
  ].sort();
  const violations = [];
  for (const f of testFiles) {
    const rel = `tests/front/${f}`;
    const count = testFsAccessCount(readText(path.join(TEST_DIR, f)));
    const limit = FROZEN_TEST_FS_ACCESS[rel] ?? 0;
    if (!withinFrozenCap(count, limit)) {
      violations.push(`${rel}: ${count} > frozen ${limit}`);
    }
  }
  assert.deepEqual(
    violations,
    [],
    formatArchFailure(
      violations.join('; '),
      'front tests must test imported behavior rather than reading source files with node:fs',
      'import the module under test and assert on its behavior instead of adding fs reads',
      'AGENT_GUIDES/testing.md',
    ),
  );
});

let screenSourceCache = null;

function readScreenSources() {
  screenSourceCache ??= JS_FILES.map((f) => ({ rel: `web/js/${f}`, src: readText(path.join(JS_DIR, f)) }));
  return screenSourceCache;
}

function countPerFile(sources, countFile) {
  const counts = {};
  for (const { rel, src } of sources) {
    const n = countFile(rel, src);
    if (n > 0) counts[rel] = n;
  }
  return counts;
}

function ceilingDrift(counts, ceilings) {
  const drift = [];
  for (const rel of [...new Set([...Object.keys(counts), ...Object.keys(ceilings)])].sort()) {
    const actual = counts[rel] ?? 0;
    const ceiling = ceilings[rel] ?? 0;
    if (actual > ceiling) drift.push(`${rel}: ${actual} > ceiling ${ceiling}`);
    if (actual < ceiling) drift.push(`${rel}: ${actual} < ceiling ${ceiling}, lower the ceiling to ${actual}`);
  }
  return drift;
}

const SERVER_COPY_MENTION = /\b(?:cop(?:y|ies|ied)|mirror\w*|duplicat\w*|replicat\w*)\b[^\n;.]*?\bserver\b|\bserver\b[^\n;.]*?\b(?:cop(?:y|ies|ied)|mirror\w*|duplicat\w*|replicat\w*)\b|\bmatch(?:es)?\s+(?:the\s+)?server\b/gi;

const SERVER_COPY_CEILINGS = {
  'web/js/admin/logins-pure.ts': 2,
  'web/js/core/paths-pure.ts': 1,
  'web/js/decks/decks-anchors-pure.ts': 1,
  'web/js/decks/decks-merge-pure.ts': 1,
  'web/js/events/events-pure.ts': 1,
  'web/js/sessions/warm-hibernate-pure.ts': 0,
  'web/js/usage/usage-explore-pure.ts': 1,
  'web/js/wakeups/wakeups-pure.ts': 1,
};

function serverCopyDrift(sources) {
  return ceilingDrift(countPerFile(sources, (rel, src) => [...src.matchAll(SERVER_COPY_MENTION)].length), SERVER_COPY_CEILINGS);
}

const RAW_IN_TURN_CEILINGS = {
  'web/js/network/network-view-state.ts': 1,
  'web/js/participants/participants-gauge.ts': 1,
  'web/js/sessions/sessions-pure.ts': 1,
  'web/js/threads/thread-sheet-pure.ts': 1,
};

const RAW_BUSY_CEILINGS = {
  'web/js/core/core-dom.ts': 1,
  'web/js/sessions/sessions-pure.ts': 1,
};

const RAW_ANSWERED_CEILINGS = {
  'web/js/documents/all-documents-groups-pure.ts': 1,
  'web/js/documents/documents-thread-pure.ts': 1,
};

const RAW_READER_STATE_CEILINGS = {
  'web/js/decks/decks-answer-pure.ts': 4,
  'web/js/decks/decks-screen-answer.ts': 2,
  'web/js/decks/decks-screen-draw.ts': 1,
  'web/js/decks/decks-screen-read.ts': 1,
  'web/js/decks/decks-version-pure.ts': 2,
  'web/js/documents/all-documents-groups-pure.ts': 2,
  'web/js/documents/documents-thread-pure.ts': 1,
  'web/js/for-you/for-you-deck-pure.ts': 3,
  'web/js/for-you/for-you-sections-pure.ts': 1,
};

const RAW_CREATE_TINTS_CEILINGS = {
  'web/js/core/core-ident.ts': 2,
};

const SCREEN_RAW_READS = [
  { name: 'in_turn', allowed: 'activity/activity-pure.ts', text: 'code', pattern: /\.in_turn\b(?!\s*=[^=])/g, ceilings: RAW_IN_TURN_CEILINGS },
  { name: 'busy', allowed: 'core/core-ident.ts', text: 'literals', pattern: /\.state\s*[!=]==\s*'busy'/g, ceilings: RAW_BUSY_CEILINGS },
  { name: 'answered', allowed: 'documents/documents-names-pure.ts', text: 'code', pattern: /(?<!\b(?:groups|counts))\.answered\b(?!\s*=[^=])/g, ceilings: RAW_ANSWERED_CEILINGS },
  { name: 'reader.state', allowed: 'documents/documents-names-pure.ts', text: 'code', pattern: /\breader\??\.state\b(?!\s*=[^=])/g, ceilings: RAW_READER_STATE_CEILINGS },
  { name: 'createTints', allowed: 'core/tints-pure.ts', text: 'code', pattern: /\bcreateTints\s*\(/g, ceilings: RAW_CREATE_TINTS_CEILINGS },
  { name: 'shades', allowed: 'core/tints-pure.ts', text: 'code', pattern: /\bshades\s*\(/g, ceilings: {} },
];


function codeWithHoles(src) {
  let out = codeWithHolesCache.get(src);
  if (out === undefined) {
    const holes = [];
    const code = stripCode(src, false, false, holes);
    out = `${code}\n${holes.join('\n')}`;
    codeWithHolesCache.set(src, out);
  }
  return out;
}

function rawReadCount(rule, rel, src) {
  if (rel === `web/js/${rule.allowed}`) return 0;
  const text = rule.text === 'literals' ? stripComments(src) : codeWithHoles(src);
  return [...text.matchAll(rule.pattern)].length;
}

function screenRawReadDrift(sources) {
  return SCREEN_RAW_READS.flatMap((rule) =>
    ceilingDrift(countPerFile(sources, (rel, src) => rawReadCount(rule, rel, src)), rule.ceilings)
      .map((line) => `${rule.name} ${line}`));
}

const SERVER_ANSWER_WRITE = /\.(?:answered|in_turn|badge|deck_state|archived_at|unread|remaining)\s*(?:=(?!=)|\+\+|--|\+=|-=)/g;

const SERVER_ANSWER_WRITE_CEILINGS = {
  'web/js/documents/documents-thread-pure.ts': 1,
  'web/js/for-you/for-you.ts': 1,
};

function serverAnswerWriteDrift(sources) {
  return ceilingDrift(countPerFile(sources, (rel, src) => [...codeWithHoles(src).matchAll(SERVER_ANSWER_WRITE)].length), SERVER_ANSWER_WRITE_CEILINGS);
}

const SENTENCE_COMPARISON = /(?:===|!==|==|!=|\.(?:includes|startsWith|endsWith|indexOf)\()\s*(['"])[^'"\\\n]*\p{L}[^\S\n]+\p{L}[^'"\\\n]*\1|(['"])[^'"\\\n]*\p{L}[^\S\n]+\p{L}[^'"\\\n]*\2\s*(?:===|!==|==|!=)/gu;

const SENTENCE_COMPARISON_CEILINGS = {
  'web/js/events/events-documents-pure.ts': 2,
};

function sentenceComparisonDrift(sources) {
  return ceilingDrift(countPerFile(sources, (rel, src) => [...stripComments(src).matchAll(SENTENCE_COMPARISON)].length), SENTENCE_COMPARISON_CEILINGS);
}

test('guardrail 16: web/js never mentions a copy of a server rule (comments included)', () => {
  const drift = serverCopyDrift(readScreenSources());
  assert.deepEqual(
    drift,
    [],
    formatArchFailure(
      drift.join('; '),
      'a screen module must not hold a copy of a server rule',
      'read the value the server sends, or move the rule to server/internal/domain/ or shared/ and test it there; lower the ceiling when a copy goes',
      'AGENT_GUIDES/screens.md',
    ),
  );
});

test('guardrail 17: in_turn, busy, answered, reader.state, createTints and shades are used only in their one allowed module', () => {
  const owners = SCREEN_RAW_READS.map((rule) => `${rule.name} in web/js/${rule.allowed}`).join('; ');
  const drift = screenRawReadDrift(readScreenSources());
  assert.deepEqual(
    drift,
    [],
    formatArchFailure(
      drift.join('; '),
      `each guarded name is read or called only in its module: ${owners}`,
      'move the read or the call into the allowed module and export the decision from it',
      'AGENT_GUIDES/screens.md',
    ),
  );
});

test('guardrail 18: a screen never writes into a server answer kept in memory', () => {
  const drift = serverAnswerWriteDrift(readScreenSources());
  assert.deepEqual(
    drift,
    [],
    formatArchFailure(
      drift.join('; '),
      'answered, in_turn, badge, deck_state, archived_at, unread and remaining are set by the server only',
      'keep the server answer read-only: compute the derived value in the module that owns it, or ask the server for it',
      'AGENT_GUIDES/screens.md',
    ),
  );
});

test('guardrail 19: a screen never decides on a sentence written in natural language', () => {
  const drift = sentenceComparisonDrift(readScreenSources());
  assert.deepEqual(
    drift,
    [],
    formatArchFailure(
      drift.join('; '),
      'a screen decides on a code the server or a catalog sends, never on a sentence',
      'compare a closed code (or a flag the server sets) instead of the text; the text is only displayed',
      'AGENT_GUIDES/screens.md',
    ),
  );
});

const SCREEN_LIMITS_MODULE = 'web/js/core/limits-pure.ts';
const SCREEN_LIMIT_LITERAL = /\b(MESSAGE_MAX|SIZE_MAX|TIMES_MAX)\s*=\s*[\d_\s*+<-]+;/;
const SCREEN_BOUNDS_PAIR = /\b(idleMinutes|contextMin|fallbackRequests|fallbackTokens)\s*:\s*\{\s*min:\s*\d/;
const SCREEN_ARRAY_LITERAL = /\[([^[\]]*)\]/g;

function screenLimitCopies(file, src) {
  const out = [];
  if (SCREEN_LIMIT_LITERAL.test(src)) out.push(`${file}: a literal written under a shared limit's name`);
  if (SCREEN_BOUNDS_PAIR.test(src)) out.push(`${file}: a literal min/max pair of the warm-standby bounds`);
  const members = Object.values(CLOSED_LISTS).flat();
  for (const [, list] of src.matchAll(SCREEN_ARRAY_LITERAL)) {
    const hit = members.filter((m) => list.includes(`'${m}'`) || list.includes(`"${m}"`));
    if (hit.length >= 2) out.push(`${file}: an array of closed-list values (${hit.join(', ')})`);
  }
  return out;
}

test('guardrail 20: a screen module never writes a copy of a shared limit; it reads web/js/core/limits-pure.ts', () => {
  const copies = readScreenSources()
    .filter(({ rel }) => rel !== SCREEN_LIMITS_MODULE)
    .flatMap(({ rel, src }) => screenLimitCopies(rel, src));
  assert.deepEqual(
    copies,
    [],
    formatArchFailure(
      copies.join('; '),
      'a screen holds no copy of a shared limit: its value comes from the generated limits module',
      'read LIMITS or CLOSED_LISTS from web/js/core/limits-pure.ts instead of writing the value again',
      'AGENT_GUIDES/screens.md',
    ),
  );
});

test('unit: guardrail 20 flags a planted copy of a shared limit and ignores a reference', () => {
  assert.equal(screenLimitCopies('a.js', 'export const MESSAGE_MAX = 32000;\n').length, 1);
  assert.equal(screenLimitCopies('b.js', 'const B = { idleMinutes: { min: 10, max: 240, default: 45 } };\n').length, 1);
  assert.equal(screenLimitCopies('c.ts', "const L = ['never', 'from_95', 'from_90'];\n").length, 1);
  assert.deepEqual(
    screenLimitCopies('d.ts', "const M = { min: 1, max: 4 };\nexport const MESSAGE_MAX = LIMITS.messageMaxLen;\nif (t === 'never') return 1;\n"),
    [],
  );
});

test('unit: ceilingDrift fails when a count grows and when it falls below the ceiling', () => {
  assert.deepEqual(ceilingDrift({ 'a.js': 3 }, { 'a.js': 2 }), ['a.js: 3 > ceiling 2']);
  assert.deepEqual(ceilingDrift({ 'a.js': 1 }, { 'a.js': 2 }), ['a.js: 1 < ceiling 2, lower the ceiling to 1']);
  assert.deepEqual(ceilingDrift({}, { 'gone.js': 1 }), ['gone.js: 0 < ceiling 1, lower the ceiling to 0']);
  assert.deepEqual(ceilingDrift({ 'a.js': 2 }, { 'a.js': 2 }), []);
});

function driftOf(drift, rel) {
  return drift.filter((line) => line.includes(rel));
}

test('unit: guardrail 16 flags a planted copy of a server rule and ignores an unrelated use of copy', () => {
  const planted = [{ rel: 'web/js/core/x.js', src: '// Mirrors server/internal/adapters/httpapi/static.go redirects\n' }];
  assert.deepEqual(driftOf(serverCopyDrift(planted), 'web/js/core/x.js'), ['web/js/core/x.js: 1 > ceiling 0']);
  const matched = [{ rel: 'web/js/admin/planted-pure.js', src: '// Matches server rule (domain.ValidatePersonalCode)\n' }];
  assert.deepEqual(driftOf(serverCopyDrift(matched), 'web/js/admin/planted-pure.js'), ['web/js/admin/planted-pure.js: 1 > ceiling 0']);
  const unrelated = [{ rel: 'web/js/messages/secret-pure.ts', src: '// Never expose or copy the secret; server never returns it.\n' }];
  assert.deepEqual(driftOf(serverCopyDrift(unrelated), 'web/js/messages/secret-pure.ts'), []);
});

test('unit: guardrail 17 flags a planted read outside its module and accepts the same read in the allowed module', () => {
  const outside = [{ rel: 'web/js/sessions/x.js', src: 'if (s.in_turn === true) return 1;\n' }];
  assert.deepEqual(driftOf(screenRawReadDrift(outside), 'web/js/sessions/x.js'), ['in_turn web/js/sessions/x.js: 1 > ceiling 0']);
  const inside = [{ rel: 'web/js/activity/activity-pure.ts', src: 'if (s.in_turn === true) return 1;\n' }];
  assert.deepEqual(driftOf(screenRawReadDrift(inside), 'web/js/activity/activity-pure.ts'), []);
  const setter = [{ rel: 'web/js/sessions/x.js', src: 's.in_turn = true;\nconst t = { in_turn: 1 };\n' }];
  assert.deepEqual(driftOf(screenRawReadDrift(setter), 'web/js/sessions/x.js'), []);
  const answered = [{ rel: 'web/js/events/y.js', src: "const x = tp('frise.answered');\nif (line.answered) return 1;\n" }];
  assert.deepEqual(driftOf(screenRawReadDrift(answered), 'web/js/events/y.js'), ['answered web/js/events/y.js: 1 > ceiling 0']);
  const shade = [{ rel: 'web/js/sessions/z.js', src: 'const t = createTints(fold);\n' }];
  assert.deepEqual(driftOf(screenRawReadDrift(shade), 'web/js/sessions/z.js'), ['createTints web/js/sessions/z.js: 1 > ceiling 0']);
  const busy = [{ rel: 'web/js/sessions/w.js', src: "if (s.state === 'busy') return 1;\n" }];
  assert.deepEqual(driftOf(screenRawReadDrift(busy), 'web/js/sessions/w.js'), ['busy web/js/sessions/w.js: 1 > ceiling 0']);
  const hole = [{ rel: 'web/js/participants/p.js', src: 'const cls = `gauge${m.in_turn ? \' tour\' : \'\'}`;\n' }];
  assert.deepEqual(driftOf(screenRawReadDrift(hole), 'web/js/participants/p.js'), ['in_turn web/js/participants/p.js: 1 > ceiling 0']);
  const nested = [{ rel: 'web/js/participants/q.js', src: 'const t = `${fmt({ a: 1 }) + m.in_turn}`;\n' }];
  assert.deepEqual(driftOf(screenRawReadDrift(nested), 'web/js/participants/q.js'), ['in_turn web/js/participants/q.js: 1 > ceiling 0']);
  const quoted = [{ rel: 'web/js/events/r.js', src: "const t = `${tp('x.answered')}`;\n" }];
  assert.deepEqual(driftOf(screenRawReadDrift(quoted), 'web/js/events/r.js'), []);
});

test('unit: guardrail 18 flags a planted write into a server answer and ignores a local variable named state', () => {
  const planted = [{ rel: 'web/js/for-you/x.js', src: 'ptData.badge = left.badge;\n' }];
  assert.deepEqual(driftOf(serverAnswerWriteDrift(planted), 'web/js/for-you/x.js'), ['web/js/for-you/x.js: 1 > ceiling 0']);
  const hole = [{ rel: 'web/js/for-you/y.js', src: 'const t = `${ptData.badge += 1}`;\n' }];
  assert.deepEqual(driftOf(serverAnswerWriteDrift(hole), 'web/js/for-you/y.js'), ['web/js/for-you/y.js: 1 > ceiling 0']);
  const local = [{ rel: 'web/js/viewer/x.js', src: 'V.state = { z: 1, x: 0, y: 0 };\nif (a.badge == 1) return;\n' }];
  assert.deepEqual(driftOf(serverAnswerWriteDrift(local), 'web/js/viewer/x.js'), []);
});

test('unit: guardrail 19 flags a planted sentence comparison and ignores a closed code', () => {
  const planted = [{ rel: 'web/js/machines/x.js', src: "if (state === 'background job') return 1;\nif ('not done yet' !== folded) return 2;\n" }];
  assert.deepEqual(driftOf(sentenceComparisonDrift(planted), 'web/js/machines/x.js'), ['web/js/machines/x.js: 2 > ceiling 0']);
  const closed = [{ rel: 'web/js/machines/y.js', src: "if (state === 'busy') return 1;\nconst t = 'a b';\n" }];
  assert.deepEqual(driftOf(sentenceComparisonDrift(closed), 'web/js/machines/y.js'), []);
});

test('regression #2659: header.top z-index stays above .p2-carousel-stage cards on mobile and desktop', () => {
  const shellNavCss = readText(path.join(WEB_DIR, 'css', 'shell-nav.css'));
  const friezeCss = readText(path.join(WEB_DIR, 'css', 'for-you-frieze.css'));
  const stageMatch = friezeCss.match(/\.p2-carousel-stage\s*\{[^}]+\}/);
  assert.ok(stageMatch, 'expected .p2-carousel-stage rule in web/css/for-you-frieze.css');
  assert.match(stageMatch[0], /isolation:\s*isolate\b/);
  const stageZ = Number(stageMatch[0].match(/z-index:\s*(\d+)/)?.[1]);
  assert.equal(stageZ, 0, `expected .p2-carousel-stage z-index: 0, got ${stageZ}`);
  const topMobileZ = Number(shellNavCss.match(/\.top\s*\{[^}]+\}/)?.[0].match(/z-index:\s*(\d+)/)?.[1]);
  const topDesktopZ = Number(
    shellNavCss.match(/@media\s*\(min-width:\s*900px\)\s*\{\s*\.top\s*\{[^}]+\}/)?.[0].match(/z-index:\s*(\d+)/)?.[1],
  );
  assert.ok(topMobileZ > 10, `expected mobile .top z-index (${topMobileZ}) > 10`);
  assert.ok(topDesktopZ > 10, `expected desktop .top z-index (${topDesktopZ}) > 10`);
});

const ANSWERED_OUTSIDE_READER = /(?<!(?:\breader|readerOf\([^()]*\))\??)(?:\.answered\b|\[['"]answered['"]\])/;
const DOCUMENT_SCREENS = /^(documents|decks|events|threads)\//;

const answeredReads = (source) => source.split('\n').filter((line) => ANSWERED_OUTSIDE_READER.test(line)).map((line) => line.trim());

test('guardrail #2854: no screen reads a document state from line.answered', () => {
  for (const source of ['if (line.answered) x();', 'const a = !!item?.answered;', "d['answered']"]) {
    assert.equal(answeredReads(source).length, 1, source);
  }
  for (const source of ['reader.answered', 'readerOf(item)?.answered']) assert.deepEqual(answeredReads(source), [], source);
  const found = JS_FILES.filter((rel) => DOCUMENT_SCREENS.test(rel))
    .flatMap((rel) => answeredReads(readText(path.join(JS_DIR, rel))).map((hit) => `${rel}: ${hit}`));
  assert.deepEqual(found, [], 'read reader.answered: the server computes the state of a document');
});

const DIRECT_LANG_PATTERNS = [
  /(?:===|!==|==|!=)\s*['"](?:fr|en)(?:[-_][A-Za-z0-9]+)?['"]/g,
  /['"](?:fr|en)(?:[-_][A-Za-z0-9]+)?['"]\s*(?:===|!==|==|!=)/g,
  /(?:\|\||\?\?)\s*['"](?:fr|en)['"]/g,
  /\.(?:localeCompare|toLocaleUpperCase|toLocaleLowerCase|toLocaleString)\s*\([^)\n]*['"](?:fr|en)(?:[-_][A-Za-z0-9]+)?['"]/g,
  /\bnew\s+Intl\.(?:DateTimeFormat|NumberFormat|Collator|PluralRules|Segmenter)\s*\(\s*['"](?:fr|en)(?:[-_][A-Za-z0-9]+)?['"]/g,
  /\[\s*['"](?:fr|en)['"]\s*\]/g,
  /['"]fr['"]\s*\|\s*['"]en['"]|['"]en['"]\s*\|\s*['"]fr['"]/g,
  /\/\^?(?:fr|en)(?:\\b|\b|[-_])[^/\n]*\/[gimsuy]*/g,
];

function directLanguageChecks(source) {
  const cleaned = stripComments(source);
  const hits = [];
  for (const re of DIRECT_LANG_PATTERNS) {
    for (const m of cleaned.matchAll(re)) hits.push(m[0]);
  }
  return hits;
}

test('guardrail #2850: no module outside web/js/i18n/ tests fr or en directly', () => {
  const planted = [
    "if (lang === 'fr') return 'oui';",
    "const x = currentAppLanguage() === 'en' ? a : b;",
    "const l = normalizeLanguage(lang) || 'en';",
    "a.localeCompare(b, 'fr', { sensitivity: 'base' });",
    "new Intl.DateTimeFormat('fr-FR', { dateStyle: 'short' });",
    "function fmt(n: number, lang: 'fr' | 'en') {}",
    "if (/^en/i.test(lang)) root.lang = 'en';",
    "return LABELS['fr'];",
  ];
  for (const sample of planted) {
    assert.ok(directLanguageChecks(sample).length > 0, `expected guardrail to catch: ${sample}`);
  }
  for (const clean of [
    "// lang === 'fr' in comment is ignored",
    "const loc = languageLocale();",
    "return tp('menu.language');",
    "compareText(a, b, { sensitivity: 'base' });",
    "new Intl.DateTimeFormat(languageLocale(), { dateStyle: 'short' });",
  ]) {
    assert.deepEqual(directLanguageChecks(clean), [], `false positive on: ${clean}`);
  }
  const violations = OWN_JS_FILES
    .filter((f) => !f.startsWith('js/i18n/') && !f.startsWith('pwa/'))
    .flatMap((f) => directLanguageChecks(readText(path.join(WEB_DIR, f))).map((hit) => `web/${f}: ${hit}`));
  assert.deepEqual(
    violations,
    [],
    formatArchFailure(
      violations.join('; '),
      'no module outside web/js/i18n/ may branch on or hardcode fr/en language codes',
      'read translations via i18n-pure.ts (tp/tn/translate/translatePlural) and locales/collation via formats-pure.ts',
      'AGENT_GUIDES/interface-texts.md',
    ),
  );
});

function processExitCalls(source) {
  const cleaned = stripComments(source);
  return cleaned.split('\n').filter((line) => /\bprocess\.exit\s*\(/.test(line)).map((line) => line.trim());
}

test('guardrail #3139: tests/front/ files never call process.exit', () => {
  for (const sample of ['process.exit(0);', 'if (echecs) process.exit(1);']) {
    assert.ok(processExitCalls(sample).length > 0, `expected guardrail to catch: ${sample}`);
  }
  for (const clean of ['// process.exit(1) in comment', 'const exitCode = 0;']) {
    assert.deepEqual(processExitCalls(clean), [], `false positive on: ${clean}`);
  }
  const testFiles = [
    ...walkWithExt(TEST_DIR, '.mjs'),
    ...walkWithExt(TEST_DIR, '.js'),
    ...walkWithExt(TEST_DIR, '.ts'),
  ].filter((f) => f !== 'architecture.test.mjs').sort();
  const violations = testFiles.flatMap(
    (f) => processExitCalls(readText(path.join(TEST_DIR, f))).map((hit) => `tests/front/${f}: ${hit}`),
  );
  assert.deepEqual(
    violations,
    [],
    formatArchFailure(
      violations.join('; '),
      'front test files must not call process.exit (it terminates a shared-process run with false green)',
      'let top-level await reject or throw an Error when cases fail instead of calling process.exit',
      'AGENT_GUIDES/testing.md',
    ),
  );
});
