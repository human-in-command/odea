/*
 * Odea v2 — the user's interface, admin-commands-pure.js:
 * pure logic for the "Agent commands" card of the /admin console: strict
 * allowlist of the `commands` block of GET /api/v3/admin/telemetry/functional,
 * EN/FR labels, 7d/30d view model. A refusal (a guardrail, a missing right) is
 * counted apart: it is no failure.
 *
 * Pure logic (neither DOM nor network; imports only `currentAppLanguage` of
 * i18n-pure.js): unit tests in tests/front/admin/admin-commands.test.mjs.
 */
// @ts-check

/**
 * Telemetry block shapes of GET /api/v3/admin/telemetry/functional.
 * @typedef {import('../../../tests/front/types/api.js').AdminCommandsTelemetry} AdminCommandsTelemetry
 */

/**
 * What the strict allowlist keeps of one window: no `totals`, only the rows the card draws.
 * @typedef {object} SanitizedCommandWindow
 * @property {number} days
 * @property {Array.<{command: string, uses: number, refused: number, errors: number, top_error: string, usage_reasons: Array.<{reason: string, name: string, uses: number}>, p50_ms: number, p95_ms: number}>} by_command
 * @property {Array.<{agent_id: number, handle: string, uses: number, refused: number, errors: number}>} by_agent
 */

import { currentAppLanguage } from '../i18n/i18n-pure.js';

const LABELS = {
  en: {
    'cmd.title': 'Agent commands',
    'cmd.win_7d': '7 days',
    'cmd.win_30d': '30 days',
    'cmd.col_command': 'Command',
    'cmd.col_agent': 'Agent',
    'cmd.col_uses': 'Uses',
    'cmd.col_failures': 'Failures',
    'cmd.col_refused': 'Refusals',
    'cmd.col_error': 'Most frequent error',
    'cmd.col_p50': 'Usual time',
    'cmd.col_p95': 'Slowest',
    'cmd.tip_failures': 'Share of uses that did not work; refusals are not counted',
    'cmd.tip_refused': 'Odea said no: a guardrail or a missing right',
    'cmd.tip_p50': 'Half of the uses that worked took at most this long',
    'cmd.tip_p95': '95 % of the uses that worked took at most this long',
    'cmd.most_active': 'Most active',
    'cmd.most_failing': 'Fail most often',
    'cmd.most_failing_tip': 'At least {n} uses',
    'cmd.no_failing': 'No agent fails.',
    'cmd.empty': 'No command counted in the last {days} days.',
    'cmd.unavailable': 'The use of commands is not available on this platform.',
    'cmd.more': '+{n} more command(s)',
    'cmd.unknown': 'unknown command',
    'cmd.error_usage': 'mistyped',
    'cmd.reason_unknown_command': 'unknown command',
    'cmd.reason_unknown_option': 'unknown option',
    'cmd.reason_option_without_value': 'option without its value',
    'cmd.reason_option_unexpected_value': 'option takes no value',
    'cmd.reason_option_repeated': 'option given twice',
    'cmd.reason_option_required': 'required option missing',
    'cmd.reason_argument_missing': 'argument missing',
    'cmd.reason_argument_extra': 'too many arguments',
    'cmd.reason_not_an_integer': 'not an integer',
    'cmd.reason_not_positive': 'not a positive number',
    'cmd.reason_not_a_choice': 'not one of the choices',
    'cmd.reason_text_missing': 'text missing',
  },
  fr: {
    'cmd.title': 'Commandes des agents',
    'cmd.win_7d': '7 jours',
    'cmd.win_30d': '30 jours',
    'cmd.col_command': 'Commande',
    'cmd.col_agent': 'Agent',
    'cmd.col_uses': 'Usages',
    'cmd.col_failures': 'Échecs',
    'cmd.col_refused': 'Refus',
    'cmd.col_error': 'Erreur fréquente',
    'cmd.col_p50': 'Durée habituelle',
    'cmd.col_p95': 'La plus lente',
    'cmd.tip_failures': 'Part des usages qui n’ont pas marché ; les refus ne comptent pas',
    'cmd.tip_refused': 'Odea a dit non : un garde-fou ou un droit manquant',
    'cmd.tip_p50': 'La moitié des usages réussis ont pris au plus ce temps',
    'cmd.tip_p95': '95 % des usages réussis ont pris au plus ce temps',
    'cmd.most_active': 'Les plus actifs',
    'cmd.most_failing': 'Échouent le plus souvent',
    'cmd.most_failing_tip': 'À partir de {n} usages',
    'cmd.no_failing': 'Aucun agent n’échoue.',
    'cmd.empty': 'Aucune commande comptée sur les {days} derniers jours.',
    'cmd.unavailable': 'Le relevé des commandes est indisponible sur cette plateforme.',
    'cmd.more': '+{n} autre(s) commande(s)',
    'cmd.unknown': 'commande inconnue',
    'cmd.error_usage': 'mal écrite',
    'cmd.reason_unknown_command': 'commande inconnue',
    'cmd.reason_unknown_option': 'option inconnue',
    'cmd.reason_option_without_value': 'option sans sa valeur',
    'cmd.reason_option_unexpected_value': 'option qui ne prend pas de valeur',
    'cmd.reason_option_repeated': 'option donnée deux fois',
    'cmd.reason_option_required': 'option obligatoire absente',
    'cmd.reason_argument_missing': 'argument manquant',
    'cmd.reason_argument_extra': 'arguments en trop',
    'cmd.reason_not_an_integer': 'pas un nombre entier',
    'cmd.reason_not_positive': 'pas un nombre positif',
    'cmd.reason_not_a_choice': 'hors des choix proposés',
    'cmd.reason_text_missing': 'texte manquant',
  },
};

/** Uses below which an agent's failure rate says nothing. */
export const MIN_USES_FOR_RATE = 20;

/** A label of the card in the active language, with `{var}` interpolation. */
/** @param {string} key @param {Record<string, string|number>|null} [vars] @returns {string} */
export function commandsT(key, vars) {
  const lang = currentAppLanguage() === 'en' ? 'en' : 'fr';
  let txt = LABELS[lang][key] ?? LABELS.fr[key] ?? key;
  for (const [k, v] of Object.entries(vars || {})) txt = txt.replaceAll(`{${k}}`, String(v));
  return txt;
}

// -- strict allowlist ------------------------------------------------------------------------

const SLUG = /^[a-z0-9][a-z0-9_-]{0,63}$/;
const list = (v) => (Array.isArray(v) ? v : []);
const slug = (v) => (typeof v === 'string' && SLUG.test(v) ? v : '');

function count(v) {
  const n = Number(v);
  return Number.isFinite(n) && n > 0 ? Math.floor(n) : 0;
}

function totals(raw) {
  const uses = count(raw && raw.uses);
  return {
    uses,
    refused: Math.min(count(raw && raw.refused), uses),
    errors: Math.min(count(raw && raw.errors), uses),
  };
}

function sanitizeWindow(raw, days) {
  const w = raw && typeof raw === 'object' ? raw : {};
  return {
    days,
    by_command: list(w.by_command).map((c) => ({
      command: slug(c && c.command),
      ...totals(c),
      top_error: slug((list(c && c.top_errors)[0] || {}).error),
      usage_reasons: list(c && c.usage_reasons).map((r) => ({
        reason: slug(r && r.reason),
        name: slug(r && r.name),
        uses: count(r && r.uses),
      })).filter((r) => r.reason && r.uses),
      p50_ms: count(c && c.p50_ms),
      p95_ms: count(c && c.p95_ms),
    })).filter((c) => c.command && c.uses),
    by_agent: list(w.by_agent).map((a) => ({
      agent_id: count(a && a.agent_id),
      handle: String((a && a.agent_handle) || '').trim(),
      ...totals(a),
    })).filter((a) => a.handle && a.uses),
  };
}

/** The `commands` block, reduced to what the card shows; null when absent. */
/** @param {object|null} payload @returns {{window_7d: SanitizedCommandWindow, window_30d: SanitizedCommandWindow}|null} */
export function sanitizeCommandUsage(payload) {
  const src = payload && payload.commands;
  if (!src || typeof src !== 'object') return null;
  return { window_7d: sanitizeWindow(src.window_7d, 7), window_30d: sanitizeWindow(src.window_30d, 30) };
}

// -- view model ------------------------------------------------------------------------------

const decimal = (n) => {
  const txt = n < 10 ? String(Math.round(n * 10) / 10) : String(Math.round(n));
  return currentAppLanguage() === 'en' ? txt : txt.replace('.', ',');
};

/** A duration in milliseconds, short: "250 ms", "2,5 s", "2 min"; "—" for none. */
/** @param {number} ms @returns {string} */
export function formatMs(ms) {
  if (!ms) return '—';
  if (ms < 1000) return `${ms} ms`;
  return ms < 60000 ? `${decimal(ms / 1000)} s` : `${decimal(ms / 60000)} min`;
}

/** The share of failures; a rare one never reads "0 %". */
/** @param {number} errors @param {number} uses @returns {string} */
export function formatFailures(errors, uses) {
  if (!uses) return '—';
  if (!errors) return '0 %';
  const pct = (errors / uses) * 100;
  return pct < 1 ? '< 1 %' : `${Math.round(pct)} %`;
}

/** The tone of a failure rate; none below the uses that make it meaningful. */
/** @param {number} errors @param {number} uses @returns {string} */
function failureTone(errors, uses) {
  if (uses < MIN_USES_FOR_RATE) return '';
  if (errors / uses >= 0.2) return 'bad';
  return errors / uses >= 0.05 ? 'warn' : '';
}

/**
 * The reasons of a command's mistyped uses, one line per reason, the most frequent first, with
 * the options or arguments concerned.
 * @param {Array.<{reason: string, name: string, uses: number}>} rows
 * @returns {Array.<{label: string, uses: number, names: string}>}
 */
function reasonLines(rows) {
  /** @type {Map.<string, {uses: number, names: Array.<{name: string, uses: number}>}>} */
  const byReason = new Map();
  for (const r of rows) {
    const group = byReason.get(r.reason) || { uses: 0, names: [] };
    group.uses += r.uses;
    if (r.name) group.names.push({ name: r.name, uses: r.uses });
    byReason.set(r.reason, group);
  }
  return [...byReason].sort((a, b) => b[1].uses - a[1].uses || a[0].localeCompare(b[0]))
    .map(([reason, group]) => {
      const key = 'cmd.reason_' + reason;
      const label = commandsT(key);
      return {
        label: label === key ? reason : label,
        uses: group.uses,
        names: group.names.sort((a, b) => b.uses - a.uses || a.name.localeCompare(b.name))
          .map((n) => `${n.name} ×${n.uses}`).join(', '),
      };
    });
}

const shown = (x) => ({
  uses: x.uses,
  refused: x.refused,
  failures: formatFailures(x.errors, x.uses),
  tone: failureTone(x.errors, x.uses),
});

/** What the card draws, for the window '7d' or '30d'. */
/** @param {{window_7d: SanitizedCommandWindow, window_30d: SanitizedCommandWindow}|null} sanitized @param {string} [windowKey] @param {{maxCommands?: number, maxAgents?: number}} [opts] @returns {object} */
export function buildCommandsCardModel(sanitized, windowKey = '7d', { maxCommands = 15, maxAgents = 5 } = {}) {
  const key = windowKey === '30d' ? '30d' : '7d';
  const win = sanitized && sanitized['window_' + key];
  if (!win) {
    return { available: false, empty: true, days: key === '30d' ? 30 : 7,
      commands: [], extraCommands: 0, active: [], failing: [] };
  }
  const byUses = (a, b) => b.uses - a.uses;
  const commands = [...win.by_command].sort((a, b) => byUses(a, b) || a.command.localeCompare(b.command));
  const agents = [...win.by_agent].sort((a, b) => byUses(a, b) || a.handle.localeCompare(b.handle));
  const failing = agents.filter((a) => a.errors && a.uses >= MIN_USES_FOR_RATE)
    .sort((a, b) => (b.errors / b.uses) - (a.errors / a.uses) || byUses(a, b));
  const line = (a) => ({ handle: a.handle, ...shown(a) });
  return {
    available: true,
    empty: !commands.length,
    days: win.days,
    commands: commands.slice(0, maxCommands).map((c) => ({
      command: c.command === 'unknown' ? commandsT('cmd.unknown') : c.command,
      ...shown(c),
      error: c.top_error === 'usage' ? commandsT('cmd.error_usage') : c.top_error || '—',
      reasons: reasonLines(c.usage_reasons),
      p50: formatMs(c.p50_ms),
      p95: formatMs(c.p95_ms),
    })),
    extraCommands: Math.max(0, commands.length - maxCommands),
    active: agents.slice(0, maxAgents).map(line),
    failing: failing.slice(0, maxAgents).map(line),
  };
}
