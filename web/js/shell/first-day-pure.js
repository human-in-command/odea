// @ts-check

/** @param {{machines?: unknown[]|null}|null|undefined} d @returns {boolean} */
export function noMachine(d) {
  if (!d || !Array.isArray(d.machines)) return false;
  return d.machines.length === 0;
}
