// @ts-check

import { doSessionName } from '../core/core.js';
import { mergeImages } from './viewer-pure.js';

/**
 * @typedef {import('./viewer-pure.js').ViewerImage} ViewerImage
 */

/** @type {Map<number | string, ViewerImage[]>} */
const register = new Map();

/**
 * @param {ViewerImage} p
 * @returns {string}
 */
export function imageAuthor(p) {
  return p.auteur ? doSessionName(/** @type {import('../core/core-ident.js').Identity | string} */ (p.auteur)) : '';
}

/**
 * @param {number | string} tid
 * @param {Array<Partial<ViewerImage>>} attachments
 */
export function recordImages(tid, attachments) {
  register.set(tid, mergeImages(register.get(tid), attachments));
}

/**
 * @param {number | string} tid
 * @returns {ViewerImage[] | undefined}
 */
export function knownImages(tid) {
  return register.get(tid);
}

