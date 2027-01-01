
export type PickerContext = import('./participant-picker.ts').PickerContext;
export type Line = import('./participant-picker-pure.ts').Line;

export type CatalogApi = {
  rawCards: () => import('./participant-picker-cards.ts').Card[];
  avatar: typeof avatar;
  updateCards: () => void;
  updateCarries: () => void;
  updateSentenceAndFooter: () => void;
  updateFooter: () => void;
  paintChipsAndDetailed: () => void;
};

import { tp } from '../i18n/i18n-pure.ts';
import { clear, h } from '../core/core.ts';
import {
  connectedMachineBlockerLine, footerText, inviteCards as cardsGuest, splitSessionsByRepo,
} from '../machines/machines-pure.ts';
import { avatar, buildCatalogZones, rawCards, updateCards } from './participant-picker-cards.ts';
import { paintChipsAndDetailed } from './participant-picker-chips.ts';

function paintLaunchDoor(ctx: PickerContext, inLoading: boolean, launched: boolean) {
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

function paintPeopleDoors(ctx: PickerContext) {
  const { doorS, doorP, inTeam } = ctx;
  const g = cardsGuest(rawCards(ctx));
  const refStart = ctx.referenceRepo();
  const { ofRepo } = splitSessionsByRepo(g.vivantes, refStart);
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

function updateCarries(ctx: PickerContext) {
  const { doorL, doorS, doorP } = ctx;
  const inLoading = !!ctx.pendingWait && !ctx.offers.length;
  const launched = ctx.offers.length > 0;

  paintLaunchDoor(ctx, inLoading, launched);
  paintPeopleDoors(ctx);

  doorL.disabled = !inLoading && !launched;
  doorL.title = (inLoading || launched) ? '' : (ctx.unavailableOnes[0] && ctx.unavailableOnes[0].reason)
    || tp('cp.launch_off');
  if (ctx.door === 'lancer' && !inLoading && !launched) ctx.door = 'sessions';

  for (const [el, name] of (([[doorL, 'lancer'], [doorS, 'sessions'], [doorP, 'personnes']]) as [HTMLElement, string][])) {
    const on = ctx.door === name;
    el.classList.toggle('on', on);
    el.setAttribute('aria-pressed', on ? 'true' : 'false');
  }
}

function paintTeamFooter(ctx: PickerContext) {
  const { teamNames, summary, go, teamVisibilityBadge } = ctx;
  const scope = (ctx.scope as HTMLSelectElement);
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

function paintMainButton(ctx: PickerContext, effective: Line[], nbLaunch: number) {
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

function dropOutdatedQuestion(ctx: PickerContext) {
  if (!ctx.opts.seat) return;
  const index = ctx.lines.findIndex((line) => line.pending || line.approval);
  const line = ctx.lines[index];
  if (!line || JSON.stringify(ctx.launchBody({ ...line, confirm: null })) === JSON.stringify(ctx.launchBody(ctx.draft))) return;
  ctx.lines.splice(index, 1);
  ctx.paintChipsAndDetailed();
}

function updateSentenceAndFooter(ctx: PickerContext) {
  dropOutdatedQuestion(ctx);
  const { partsHead, parts, inside, initialMsgBlock, teamVisibilityBadge, summary, created } = ctx;
  const team = ctx.teamZone();
  partsHead.hidden = team;
  parts.hidden = team;
  if (team) inside.hidden = true;

  const effective = team ? [] : ctx.linesAll();
  const nbLaunch = effective.filter((l) => l.state !== 'existante').length;
  const nbInv = effective.length - nbLaunch;

  if (initialMsgBlock) {
    initialMsgBlock.hidden = team || !(nbInv > 0 && nbLaunch === 0);
  }

  if (team) { paintTeamFooter(ctx); return; }
  if (teamVisibilityBadge) teamVisibilityBadge.hidden = true;

  summary.textContent = effective.length
    ? footerText({ participants: effective.length, lancees: nbLaunch, creation: created })
    : created ? tp('cp.nothing_selected') : tp('cp.pick_or_add');

  paintMainButton(ctx, effective, nbLaunch);
  if (ctx.opts.seat) {
    summary.textContent = '';
    ctx.go.textContent = tp('structures.launch');
    ctx.go.disabled = nbLaunch !== 1 || !!ctx.why(effective);
  }
}

export function createCatalog(ctx: PickerContext): CatalogApi {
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
