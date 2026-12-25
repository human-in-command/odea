// @ts-check

/**
 * @typedef {object} MachineRow
 * @property {string} [kind]
 * @property {string} [machine]
 * @property {boolean} [mine]
 * @property {string} [retired_at]
 * @property {string} [merged_into]
 * @property {{os?: string, wsl?: boolean}} [system]
 * @property {string|number} [id]
 * @property {boolean} [retired]
 * @property {boolean} [access_cut]
 * @property {Array<{declaration?: {tool?: string | null, version?: string | null} | null, agent_type?: string | null, state?: string | null}> | null} [sessions]
 * @property {{alive?: boolean} | null} [connector]
 */

/**
 * @typedef {object} WindowsFile
 * @property {string} name
 * @property {string} content
 */

/**
 * @typedef {object} BrowserNav
 * @property {string} [userAgent]
 * @property {number} [maxTouchPoints]
 */

import { isMine, machineHealth } from './machines-view-pure.js';

/** @param {MachineRow} p @returns {boolean} */
export function canReconnect(p) {
  return isMine(p) && (p.kind || 'machine') === 'machine' && machineHealth(p) !== 'live';
}

/** @param {MachineRow|null|undefined} m @returns {boolean} */
export function canReturn(m) {
  return !!m && m.mine === true && (m.kind || 'machine') === 'machine' && !!m.retired_at && !m.merged_into;
}

/** @param {MachineRow|null|undefined} p @returns {string|null} */
export function reconnectSystem(p) {
  const sys = (p && p.system) || {};
  if (sys.os === 'windows') return 'windows';
  if (sys.os === 'darwin') return 'macos';
  if (sys.os === 'linux') return sys.wsl ? 'wsl' : 'linux';
  return null;
}

const BATCH_SAFE = /^[\x20-\x7e]+$/;

/**
 * Wrapped in a batch file because double-clicking a .ps1 opens an editor; window stays open on failure only.
 * @param {string} machine @param {string} line @returns {WindowsFile|null}
 */
export function windowsFile(machine, line) {
  const name = String(machine || '');
  const l = String(line || '');
  if (!/^[a-z0-9][a-z0-9-]*$/i.test(name)) return null;
  if (!BATCH_SAFE.test(l) || /["%]/.test(l)) return null;
  return {
    name: `odea-${name}.cmd`,
    content: ['@echo off', 'title Odea',
      `powershell -NoProfile -ExecutionPolicy Bypass -Command "${l}"`,
      'if errorlevel 1 pause', ''].join('\r\n'),
  };
}

/** @param {BrowserNav|null|undefined} nav @returns {string|null} */
/** @param {BrowserNav | null | undefined} nav @returns {string | null} */
export function browserSystem(nav) {
  const ua = String((nav && nav.userAgent) || '');
  if (/Android|iPhone|iPad|Mobile/i.test(ua)) return 'phone';
  // An iPad says it is a Mac; a Mac has no touch screen.
  if (/Macintosh/i.test(ua)) return Number(nav && nav.maxTouchPoints) > 1 ? 'phone' : 'macos';
  if (/Windows/i.test(ua)) return 'windows';
  return /Linux|X11/i.test(ua) ? 'linux' : null;
}

/** @param {MachineRow} p @returns {boolean} */
const answers = (p) => isMine(p) && (p.kind || 'machine') === 'machine' && machineHealth(p) === 'live';

/** @param {MachineRow[]|null|undefined} machines @returns {string[]} */
export function answering(machines) {
  return (machines || []).filter(answers).map((p) => p.machine || '');
}

/** @param {MachineRow[]|null|undefined} machines @param {string[]} before @returns {MachineRow|null} */
export function newcomer(machines, before) {
  return (machines || []).find((p) => answers(p) && !before.includes(p.machine || '')) || null;
}
