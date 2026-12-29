
import { FADE_MS } from './network-birth.ts';
import { REDUCED } from './network-palette.ts';
import { replayCut } from './network-timeline.ts';
import { fadeIsland } from './network-plates.ts';
import { fadeStep, heldSessions, inDisc, inWedge, keptForState, keptNodes, scheduledThreads } from './network-filter-pure.ts';
import { networkFilter } from './network-filter.ts';
import { sieveCounts } from './network-filter-counts.ts';
import { sceneGraph } from './network-facts.ts';
import { hideTip } from './network-tips.ts';
import { highlight } from './network-pointer.ts';
import { passes, sieve } from './network-sieve.ts';
import { repoG5 } from './network-g5-facts.ts';
import { updateIslands } from './network-islands.ts';

export function applySieve(t: number) {
  // Wall-clock delta keeps fade duration consistent across frame rates.
  const dt = t - sieve.t;
  sieve.t = t;
  const replaying = replayCut() !== null;
  const chosen = networkFilter(), active = chosen.size > 0 && !replaying;
  const scheduled = scheduledThreads(sceneGraph().sceneThreads);
  const { kinds, counts } = sieveCounts(replaying);
  sceneGraph().filterBar.update(counts, replaying);
  const then = replaying;
  if (chosen !== sieve.chosen || !active) {
    sieve.chosen = chosen;
    for (const m of [sieve.memory, sieve.seated, sieve.armed]) m.clear();
  }
  sieve.kept = null;
  let decks: Map<string, number> | null = null;
  if (active) {
    const matching: Set<string> = new Set();
    const waiting: Set<string> = new Set();
    decks = new Map();
    for (const [n, list] of kinds) {
      if (!list.some((k) => chosen.has(k))) continue;
      (keptForState(list, chosen) ? matching : waiting).add(n.id);
      decks.set(repoG5(n), (decks.get(repoG5(n)) || 0) + 1);
    }
    const armed = chosen.has('scheduled') ? scheduled.map((x) => 't:' + x.id) : [];
    const heldPairs: Array<[Map<string, number>, Iterable<string>]> = [[sieve.memory, matching], [sieve.seated, waiting], [sieve.armed, armed]];
    const hovered = sceneGraph().hoverNode;
    const [held, heldSeated, heldArmed] = heldPairs
      .map(([memory, ids]) => heldSessions(memory, ids, Date.now(), hovered ? hovered.id : null));
    const links = [], anchors = [];
    for (const l of sceneGraph().links.values()) links.push({ from: l.source.id, to: l.target.id, session: !!l.source.sess });
    for (const n of sceneGraph().nodes.values()) if (n.humain && !n.invite && !n.teammate) anchors.push(n.id);
    sieve.kept = keptNodes(held, links, anchors, heldSeated, heldArmed);
  }
  if (then) {
    const born = [...sceneGraph().nodes.values()].filter((n) => !n.sess?.__then?.unborn);
    if (born.length < sceneGraph().nodes.size) sieve.kept = new Set(born.map((n) => n.id));
  }
  const decksSig = decks ? [...decks].sort().join('|') : 'all';
  if (decksSig !== sieve.decksSig) { sieve.decksSig = decksSig; sieve.decks = decks; updateIslands(); }
  if (!sieve.kept && !sieve.shown.size && !sieve.veiling) return;

  const fade = REDUCED ? 0 : FADE_MS;
  for (const id of sieve.shown.keys()) if (!sceneGraph().nodes.has(id)) sieve.shown.delete(id);
  sieve.repos.clear();
  for (const n of sceneGraph().nodes.values()) {
    const target = passes(n.id) ? 1 : 0;
    const v = sceneGraph().aviz.get(n.id) || sceneGraph().hviz.get(n.id) || sceneGraph().tviz.get(n.id);
    // Nodes born hidden stay invisible without fading in.
    const from = sieve.shown.get(n.id) ?? (!target && (!v || v.ne !== undefined) ? 0 : 1);
    const next = fadeStep(from, target, dt, fade);
    if (next === 1) sieve.shown.delete(n.id); else sieve.shown.set(n.id, next);
    if (n.sess) sieve.repos.set(repoG5(n), Math.max(sieve.repos.get(repoG5(n)) || 0, next));
  }
  for (const o of sceneGraph().iles || []) {
    if (o.il) {
      const f = sieve.repos.get(o.il.repo) ?? (sieve.kept ? 0 : 1);
      o.sieveFade = f;
      (o.grp as { visible: boolean }).visible = f > 0;
      fadeIsland(o.opacities as Parameters<typeof fadeIsland>[0], (o.il.fade ?? 1) * f);
    } else if (o.perimeter) {
      (o.grp as { visible: boolean }).visible = true;
      const places = sieve.kept ? [...sieve.kept].flatMap((id) => { const n = sceneGraph().nodes.get(id); return n && n.__g5 ? [n.__g5] : []; }) : null;
      for (const x of (o.grp as { children: Array<{ visible: boolean; userData: { quarter?: Parameters<typeof inWedge>[1]; disc?: Parameters<typeof inDisc>[1] } }> }).children) {
        const { quarter, disc } = x.userData;
        if (quarter) x.visible = !places || places.some((p) => inWedge(p, quarter));
        else if (disc) x.visible = !places || places.some((p) => inDisc(p, disc));
      }
    }
  }
  // One extra pass once cleared to lift remaining veils.
  sieve.veiling = !!sieve.kept || sieve.shown.size > 0;
}

// Clear hover highlight and tooltip when filter changes.
addEventListener('odea:network-filter', () => {
  if (!sceneGraph().G) return;
  highlight(null);
  hideTip();
});
