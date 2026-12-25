// @ts-check
// Server accepts participants by handle#code (or handle), not an agent field.

/**
 * @param {string} subject
 * @param {string} address
 * @returns {{ subject: string, participants: string[] }}
 */
export function oneToOneRequest(subject, address) {
  return { subject: subject, participants: [address] };
}
