import { register } from 'node:module';
import { createHook, executionAsyncId } from 'node:async_hooks';

register('./setup-worlds-hooks.mjs', import.meta.url);

Object.defineProperty(globalThis, 'performance', { value: performance, writable: true, configurable: true });

const targets = [globalThis, Date, performance, Math, navigator];
const owners = new Map();
let loading = null;
let installed = null;

const snapshot = () => new Map(targets.map((target) => [target,
  new Map(Reflect.ownKeys(target).filter((key) => typeof key === 'string')
    .map((key) => [key, Object.getOwnPropertyDescriptor(target, key)]))]));

const same = (a, b) => a && b && a.value === b.value && a.get === b.get && a.set === b.set;

function changes(from, to) {
  const list = [];
  for (const [target, after] of to) {
    const before = from.get(target);
    for (const key of new Set([...before.keys(), ...after.keys()])) {
      if (!same(before.get(key), after.get(key))) list.push({ target, key, before: before.get(key), after: after.get(key) });
    }
  }
  return list;
}

function put(list, side) {
  for (const change of list) {
    if (change[side]) Object.defineProperty(change.target, change.key, change[side]);
    else delete change.target[change.key];
  }
}

function leave() {
  if (!installed) return;
  installed.patch = changes(installed.base, snapshot());
  put(installed.patch, 'before');
  installed = null;
}

export function openWorld() {
  leave();
  loading = installed = { base: snapshot(), patch: [] };
}

function enter(world) {
  if (world === installed) return;
  leave();
  put(world.patch, 'after');
  installed = world;
}

createHook({
  init(id, type) {
    const world = owners.get(executionAsyncId()) ?? (type === 'Test' ? loading : undefined);
    if (world) owners.set(id, world);
  },
  before(id) {
    const world = owners.get(id);
    if (world) enter(world);
  },
  destroy(id) {
    owners.delete(id);
  },
}).enable();
