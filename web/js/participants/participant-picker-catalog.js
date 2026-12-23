/*
 * Odea v2 — participant-picker-catalog.js: the three door summaries and the
 * sentence/footer painting of the picker (see participant-picker.js), which wire the
 * candidate cards (participant-picker-cards.js) and the "Selected" chips
 * (participant-picker-chips.js) to the shared context.
 *
 * Native ES module, no build tool; wired by participant-picker.js through a
 * shared context object.
 */

/** @typedef {import('./participant-picker.js').PickerContext} PickerContext */
/** @typedef {import('./participant-picker-pure.js').Line} Line */

/**
 * What `createCatalog` adds to the context.
 * @typedef {object} CatalogApi
 * @property {() => import('./participant-picker-cards.js').Card[]} rawCards
 * @property {typeof avatar} avatar
 * @property {() => void} updateCards
 * @property {() => void} updateCarries
 * @property {() => void} updateSentenceAndFooter
 * @property {() => void} updateFooter
 * @property {() => void} paintChipsAndDetailed
 */

import { tp } from '../i18n/i18n-pure.js';
import { clear, h } from '../core/core.js';
import {
  connectedMachineBlockerLine, footerText, inviteCards as cardsGuest, splitSessionsByRepo,
} from '../machines/machines-pure.js';
import { avatar, buildCatalogZones, rawCards, updateCards } from './participant-picker-cards.js';
import { paintChipsAndDetailed } from './participant-picker-chips.js';

/**
 * The summary of the "Spawn" door.
 * @param {PickerContext} ctx @param {boolean} inLoading @param {boolean} launched
 */
function paintLaunchDoor(ctx, inLoading, launched) {
  const { doorL } = ctx;
  clear(doorL).append(
    h('span', { class: 'fp-door-t' }, h('span', { text: tp('cp.launch_agent') })),
    h('span', {
      class: 'fp-door-d',
      text: inLoading ? tp('cp.reading_machines')
        : !launched ? (connectedMachineBlockerLine(ctx.machinesWithoutOffer) || tp('cp.no_machine'))
          : ctx.draft.repo ? tp('cp.ready_on', { depot: ctx.draft.repo }) : tp('cp.pick_project_model'),
    }),
  );
}

/** The summaries of the "Open sessions" and "People" doors. */
function paintPeopleDoors(/** @type {PickerContext} */ ctx) {
  const { doorS, doorP, inTeam } = ctx;
  const g = cardsGuest(rawCards(ctx));
  const refStart = ctx.referenceRepo();
  const { duDepot: ofRepo } = splitSessionsByRepo(g.vivantes, refStart);
  clear(doorS).append(
    h('span', { class: 'fp-door-t' },
      h('span', { text: tp('cp.open_sessions') }),
      h('span', { class: 'fp-door-n', text: String(g.vivantes.length) })),
    h('span', {
      class: 'fp-door-d',
      text: ofRepo.length ? tp('cp.count_on', { n: ofRepo.length, depot: refStart, total: g.vivantes.length })
        : g.vivantes.length ? tp('cp.listening', { n: g.vivantes.length }) : tp('cp.none_open'),
    }),
  );
  clear(doorP).append(
    h('span', { class: 'fp-door-t' },
      h('span', { text: tp('cp.people') }),
      h('span', { class: 'fp-door-n', text: String(g.humains.length + g.pretes.length) })),
    h('span', { class: 'fp-door-d', text: inTeam ? tp('cp.team_and_lent') : g.humains.length ? tp('cp.human_accounts') : tp('cp.team_guest') }),
  );
}

/** @param {PickerContext} ctx */
function updateCarries(ctx) {
  const { doorL, doorS, doorP } = ctx;
  const inLoading = !!ctx.pendingWait && !ctx.offers.length;
  const launched = ctx.offers.length > 0;

  paintLaunchDoor(ctx, inLoading, launched);
  paintPeopleDoors(ctx);

  doorL.disabled = !inLoading && !launched;
  doorL.title = (inLoading || launched) ? '' : (ctx.unavailableOnes[0] && ctx.unavailableOnes[0].reason)
    || tp('cp.launch_off');
  if (ctx.door === 'lancer' && !inLoading && !launched) ctx.door = 'sessions';

  for (const [el, name] of /** @type {[HTMLElement, string][]} */ ([[doorL, 'lancer'], [doorS, 'sessions'], [doorP, 'personnes']])) {
    const on = ctx.door === name;
    el.classList.toggle('on', on);
    el.setAttribute('aria-pressed', on ? 'true' : 'false');
  }
}

/**
 * The footer of a team thread, which has no participant to choose.
 * @param {PickerContext} ctx
 */
function paintTeamFooter(ctx) {
  const { teamNames, summary, go, teamVisibilityBadge } = ctx;
  const scope = /** @type {HTMLSelectElement} only a new thread has a team scope */ (ctx.scope);
  const selectedTeamName = teamNames.get(scope.value)
    || (scope.selectedOptions && scope.selectedOptions[0] && scope.selectedOptions[0].textContent) || '';
  const visibleText = selectedTeamName ? tp('cp.team_visible_to', { team: selectedTeamName }) : tp('cp.team_note');
  if (teamVisibilityBadge) {
    teamVisibilityBadge.textContent = visibleText;
    teamVisibilityBadge.hidden = false;
  }
  summary.textContent = visibleText;
  go.textContent = tp('cp.create_team');
  go.disabled = false;
}

/**
 * The label and the state of the main button.
 * @param {PickerContext} ctx @param {Line[]} effective @param {number} nbLaunch
 */
function paintMainButton(ctx, effective, nbLaunch) {
  const { created, go } = ctx;
  const nbInv = effective.length - nbLaunch;
  if (created) {
    go.textContent = nbLaunch > 0 ? (effective.length > 1 ? tp('cp.create_launch_n', { n: effective.length }) : tp('cp.create_launch'))
      : nbInv > 0 ? tp('cp.create_n', { n: nbInv }) : tp('cp.create');
    go.disabled = !!ctx.why(effective);
  } else {
    go.textContent = nbLaunch > 0 && nbInv === 0
      ? (nbLaunch > 1 ? tp('cp.launch_n', { n: nbLaunch }) : tp('cp.launch_here'))
      : effective.length > 1 ? tp('cp.add_n_arrow', { n: effective.length }) : tp('cp.add_to_thread');
    go.disabled = effective.length === 0 || !!ctx.why(effective);
  }
}

/** @param {PickerContext} ctx */
function updateSentenceAndFooter(ctx) {
  const { partsHead, parts, inside, initialMsgBlock, teamVisibilityBadge, summary, created } = ctx;
  const team = ctx.teamZone();
  partsHead.hidden = team;
  parts.hidden = team;
  if (team) inside.hidden = true;

  const effective = team ? [] : ctx.linesAll();
  const nbLaunch = effective.filter((l) => l.state !== 'existante').length;
  const nbInv = effective.length - nbLaunch;

  if (initialMsgBlock) {
    // Shown when creating a thread with invitees without a spawn (for spawns, the "First
    // instructions" field already serves as the 1st message).
    initialMsgBlock.hidden = team || !(nbInv > 0 && nbLaunch === 0);
  }

  if (team) { paintTeamFooter(ctx); return; }
  if (teamVisibilityBadge) teamVisibilityBadge.hidden = true;

  summary.textContent = effective.length
    ? footerText({ participants: effective.length, lancees: nbLaunch, creation: created })
    : created ? tp('cp.nothing_selected') : tp('cp.pick_or_add');

  paintMainButton(ctx, effective, nbLaunch);
}

/**
 * @param {PickerContext} ctx
 * @returns {CatalogApi}
 */
export function createCatalog(ctx) {
  buildCatalogZones(ctx);
  const sentence = () => updateSentenceAndFooter(ctx);
  return {
    rawCards: () => rawCards(ctx),
    avatar,
    updateCards: () => updateCards(ctx),
    updateCarries: () => updateCarries(ctx),
    updateSentenceAndFooter: sentence,
    updateFooter: sentence,
    paintChipsAndDetailed: () => paintChipsAndDetailed(ctx),
  };
}
