import * as module from 'node:module';

const { stripTypeScriptTypes } = module;
const FOLDER = new URL('./network/', import.meta.url).href;
const WEB = new URL('../../web/js/', import.meta.url).href;
const LOCALES = new URL('../../web/js/i18n/locales/', import.meta.url).href;
const OPEN = new URL('./setup-worlds-open.mjs', import.meta.url).href;
const WORLD = 'world';
const stripped = new Map();
const plain = new Map();

const fileName = (url) => url.pathname.slice(url.pathname.lastIndexOf('/') + 1);
const isTestFile = (url) => url.href.startsWith(FOLDER) && url.pathname.endsWith('.test.mjs');

function worldOf(parentURL) {
  if (!parentURL) return null;
  const parent = new URL(parentURL);
  return parent.searchParams.get(WORLD) ?? (isTestFile(parent) ? fileName(parent) : null);
}

export async function resolve(specifier, context, nextResolve) {
  const resolved = await nextResolve(specifier, context);
  const world = worldOf(context.parentURL);
  if (!world) return resolved;
  const url = new URL(resolved.url);
  if (url.href.startsWith(LOCALES)) return resolved;
  if (!url.href.startsWith(WEB) && !(url.href.startsWith(FOLDER) && !isTestFile(url))) return resolved;
  url.searchParams.set(WORLD, world);
  return { ...resolved, url: url.href };
}

async function shared(file, context, nextLoad) {
  let loaded = stripped.get(file.pathname);
  if (!loaded) {
    const { source } = await nextLoad(file.href, context);
    loaded = { format: 'module', shortCircuit: true,
      source: stripTypeScriptTypes(Buffer.from(source).toString(), { sourceUrl: file.pathname }) };
    stripped.set(file.pathname, loaded);
  }
  return loaded;
}

async function sharedPlain(file, context, nextLoad) {
  let loaded = plain.get(file.pathname);
  if (!loaded) {
    const { source } = await nextLoad(file.href, context);
    loaded = { format: 'module', shortCircuit: true, source: Buffer.from(source).toString() };
    plain.set(file.pathname, loaded);
  }
  return loaded;
}

export async function load(url, context, nextLoad) {
  const file = new URL(url);
  if (file.searchParams.has(WORLD)) {
    if (stripTypeScriptTypes && file.pathname.endsWith('.ts')) return shared(file, context, nextLoad);
    if (file.pathname.endsWith('.mjs')) return sharedPlain(file, context, nextLoad);
  }
  const loaded = await nextLoad(url, context);
  if (!isTestFile(file)) return loaded;
  const open = `${OPEN}?${WORLD}=${encodeURIComponent(fileName(file))}`;
  return { ...loaded, source: `import ${JSON.stringify(open)}; ${loaded.source}` };
}
