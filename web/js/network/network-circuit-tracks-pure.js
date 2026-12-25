// @ts-check

export const CIRCUIT_ROUTING = { trunk: 0.35, rounds: 4 };
/** @param {number} launched sessions of the project standing in the crown of another */
export const circuitSeating = (launched) => ({ crossing: 150, orders: launched <= 20 ? 200 : Math.round(Math.max(24, 80000 / (launched * launched))) });
export const CIRCUIT_GROUNDS = { clear: 210, behind: 130, plate: 105 };
export const CIRCUIT_HUMAN = 19;
export const CIRCUIT_SPREAD = 0.98;

/** @param {number} way the pointer's forward on the thread (-1 back, 0 at rest, 1 set forward by a hover) @param {number} heat the activity of the last hour */
export const trackLift = (way, heat) => (way > 0 ? 0.55 : 0.45 * heat);

/** @param {number} who those who take part, the human included */
export const circuitTrackWidth = (who) => 1.2 + Math.min(9, 1.8 + 2.2 * (who - 2));

/** @param {number} messages of the last hour */
export const trackHeat = (messages) => Math.round(Math.min(1, Math.sqrt(Math.max(0, messages) / 30)) * 5) / 5;

/** @param {number} heat @param {boolean} human a thread of the human's @param {boolean} light */
export const trackOpacity = (heat, human, light) => ((human ? 0.6 : 0.34) + (human ? 0.4 : 0.58) * heat) * (light ? 0.95 : 0.85);

/**
 * @param {import('./network-city-tracks-pure.js').Track[]} tracks @param {Iterable<string>} ends of the thread
 * @param {(id: string) => boolean} seen
 */
export function circuitShownTracks(tracks, ends, seen) {
  const cut = [...ends].some((e) => !seen(e));
  return tracks.filter((t) => seen(t.end)).map((track) => ({ track, trunk: cut ? undefined : track.drawn }));
}
