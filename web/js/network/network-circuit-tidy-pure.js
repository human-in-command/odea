// @ts-check

export const TIDY = { GAIN: 0.1, TRAVEL: 0.2 };

/** @param {number} now @param {number} then @param {number} travelled */
export function worthTidying(now, then, travelled) {
  return now > 0 && then + travelled * TIDY.TRAVEL <= now * (1 - TIDY.GAIN);
}
