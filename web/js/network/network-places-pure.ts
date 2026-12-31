export type Placed = { repo: string; R: number; x: number; z: number };

export function drawn(name: string) {
  let h = 0x811c9dc5;
  for (let i = 0; i < name.length; i++) h = Math.imul(h ^ name.charCodeAt(i), 0x01000193);
  h = Math.imul(h ^ (h >>> 16), 0x85ebca6b);
  h = Math.imul(h ^ (h >>> 13), 0xc2b2ae35);
  return ((h ^ (h >>> 16)) >>> 0) / 4294967296;
}

export function apart(set: Placed[], gap: number, rounds: number) {
  for (let k = 0, moved = true; moved && k < rounds; k++) {
    moved = false;
    for (let i = 0; i < set.length; i++) for (let j = i + 1; j < set.length; j++) {
      const a = set[i], b = set[j];
      let dx = b.x - a.x, dz = b.z - a.z, d = Math.hypot(dx, dz);
      const q = a.R + b.R + gap - d;
      if (q <= 1e-6) continue;
      if (d < 1e-6) { dx = 1; dz = 0; d = 1; }
      const share = b.R * b.R / (a.R * a.R + b.R * b.R), e = q / d;
      a.x -= dx * e * share; a.z -= dz * e * share;
      b.x += dx * e * (1 - share); b.z += dz * e * (1 - share);
      moved = true;
    }
  }
}
