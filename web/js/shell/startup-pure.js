// @ts-check

/**
 * @typedef {object} SessionAnswer
 * @property {boolean} [authenticated]
 */

/**
 * @param {() => Promise<SessionAnswer>} readSession
 * @param {() => Promise<unknown>} readForYou
 * @returns {{session: Promise<SessionAnswer>, pourToi: Promise<unknown>}}
 */
export function leave(readSession, readForYou) {
  const forYou = readForYou();
  const session = readSession();
  // Prevent unhandled rejection if session fails first (401).
  forYou.catch(() => {});
  return { session, pourToi: forYou };
}

/**
 * @param {() => Promise<SessionAnswer>} readSession
 * @param {() => Promise<unknown>} readForYou
 * @param {((answer: SessionAnswer, pourToi: Promise<unknown>) => void)|null} [open]
 * @returns {Promise<SessionAnswer>}
 */
export async function startUp(readSession, readForYou, open) {
  const { session, pourToi: forYou } = leave(readSession, readForYou);
  const answer = await session;
  if (answer.authenticated && open) open(answer, forYou);
  return answer;
}
