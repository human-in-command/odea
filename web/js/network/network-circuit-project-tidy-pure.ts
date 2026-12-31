import type { Citizen, Ground } from './network-circuit-places-pure.ts';
import type { Net } from './network-circuit-seating-pure.ts';


const nameOf = (n: Citizen) => n.chain || n.id;



const LEAST_MOVE = 1;

export function tidyProjects<T extends { id: string; x: number; z: number }>(
  projects: { repo: string; members: Citizen[]; kept: Ground }[],
  nets: Net[],
  towers: T[],
) {
  const sizes: Map<string, number> = new Map();
  const centers: Map<string, { x: number; z: number; R: number }> = new Map();
  const moves = projects.flatMap(({ repo, members, kept }) => {
    const aim = kept.aim, at = kept.at || { x: 0, z: 0 };
    if (!aim) return [];
    const center = aim, shift = { x: center.x - at.x, z: center.z - at.z };
    const moved = members.flatMap((n) => {
      const name = nameOf(n), from = kept.seats.get(name), to = aim.seats.get(name);
      return from && to && Math.max(Math.hypot(to.x - from.x, to.z - from.z), Math.hypot(to.x - from.x + shift.x, to.z - from.z + shift.z)) > LEAST_MOVE
        ? [{ id: n.id, repo, name, from: { x: from.x, z: from.z }, to: { x: to.x, z: to.z }, shift }] : [];
    });
    if (moved.length) {
      sizes.set(repo, aim.R);
      centers.set(repo, { x: center.x, z: center.z, R: aim.R });
    }
    return moved;
  });
  const by = new Map(moves.map((m) => [m.id, { x: m.to.x - m.from.x + m.shift.x, z: m.to.z - m.from.z + m.shift.z }]));
  return { moves, sizes, centers, towers: towers.map((t) => { const d = by.get(t.id); return d ? { ...t, x: t.x + d.x, z: t.z + d.z } : t; }) };
}

// Spread wider than deep to fill a widescreen; FREE reserves human and front-sightline clearance.
