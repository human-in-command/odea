// @ts-check
/*
 * Odea v2 — network-city-rise-pure.js: what a tower of the city shows from one frame to the next.
 * Its height joins the one read, never jumping to it. At work a light climbs it, the faster the
 * more tokens the session produces.
 *
 * Pure logic: neither DOM nor network.
 */

import { CITY_CONTEXT_CAP, CITY_HEIGHT } from './network-city-places-pure.js';

/** The height of a floor: 20,000 tokens of context. */
export const CITY_FLOOR = CITY_HEIGHT * 20_000 / CITY_CONTEXT_CAP;
/** The floors of dark between two climbs. */
export const CITY_PAUSE = 4;
/** Units per second on the way to a new height, up and down. */
const JOINS = 24, FALLS = 8;
/** Floors a second: a session that produces little, the most, and what ten times more adds. */
const SLOWEST = 2, FASTEST = 10, TENFOLD = 4, LITTLE = 500;
/** The seconds in which the light takes on most of a new speed. */
const EASE = 3;
/** The slices of the token series that make the rate, and their minutes. */
const SLICES = 3, SLICE_MIN = 5;

/**
 * The tokens a session produced per minute over its last slices.
 * @param {number[]|null|undefined} series tokens per slice, oldest first
 */
export function outputRate(series) {
  return (series || []).slice(-SLICES).reduce((sum, n) => sum + n, 0) / (SLICES * SLICE_MIN);
}

/** Floors a second for a rate, softened: ten times the tokens shows without flickering. */
export function climbSpeed(/** @type {number} */ rate) {
  return Math.min(FASTEST, SLOWEST + TENFOLD * Math.log10(1 + Math.max(0, rate) / LITTLE));
}

/**
 * @typedef {{h: number, speed: number, run: number, at: number}} Rise the height shown, the floors
 *   a second of the light, how far it is in its climb (0 to 1) and when it was last drawn, in seconds
 */

/**
 * @param {Rise|undefined} had what was shown the frame before
 * @param {{read: number, rate: number, now: number, start?: number, still?: boolean}} on `start`:
 *   where the climb of a new tower begins, so that towers do not climb as one; `still`: no motion
 *   (reduced motion, replay), the height is the one read
 * @returns {Rise}
 */
export function rise(had, { read, rate, now, start = 0, still }) {
  const wanted = climbSpeed(rate);
  if (!had) return { h: read, speed: wanted, run: start, at: now };
  const dt = Math.max(0, now - had.at);
  const h = still ? read : read > had.h ? Math.min(read, had.h + JOINS * dt) : Math.max(read, had.h - FALLS * dt);
  const speed = had.speed + (wanted - had.speed) * Math.min(1, dt / EASE);
  // the climb adds up, so that a new speed or a new floor never moves the light
  const run = (had.run + Math.min(dt, 1) * speed / (Math.ceil(h / CITY_FLOOR) + CITY_PAUSE)) % 1;
  return { h, speed, run, at: now };
}

/**
 * @param {Map<string, Rise>|undefined} had
 * @param {{forest: boolean, round: boolean, wasRound: boolean|undefined, switched?: boolean, snap?: boolean, gliding?: boolean}} view
 */
export function risesForView(had, { forest, round, wasRound, switched = false, snap = false, gliding = false }) {
  if (forest) return { rises: undefined, snap: false };
  const reset = !!switched || wasRound !== round;
  return { rises: reset ? undefined : had, snap: reset ? true : snap && gliding };
}

/** The share of the lifetime of a cache over which its tower goes out. */
const FADES = 0.25;

/**
 * How warm the prompt cache of a session still is, from 1 to 0: whole, then going out over the
 * last quarter of its lifetime. Cold when the lifetime or the last call to the model is unknown.
 * @param {string|null|undefined} last when the model was last called
 * @param {number|null|undefined} lifetimeMin of the cache of its tool
 * @param {number} nowMs
 */
export function cacheWarmth(last, lifetimeMin, nowMs) {
  const at = Date.parse(last || '');
  if (!lifetimeMin || Number.isNaN(at)) return 0;
  const left = 1 - Math.max(0, nowMs - at) / (lifetimeMin * 60_000);
  return Math.max(0, Math.min(1, left / FADES));
}
