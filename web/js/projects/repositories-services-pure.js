// @ts-check
/*
 * Odea v2 — repositories-services-pure.js:
 * The published services of a project: what the card shows and each one's measured exposure.
 * DOM-free; tested in tests/front/projects/repositories.test.mjs.
 */

/** @typedef {import('../../../tests/front/types/api.generated.js').OwnServiceJSON} OwnService */

/** Summarizes collector-measured exposure and audit status for a service card.
 * @param {OwnService} service
 */
export function serviceExposureSummary(service) {
  const exp = service && service.exposure;
  if (!exp) {
    return {
      measured: false,
      dangerous: false,
      scope: '',
      authRequired: false,
      summary: '',
    };
  }
  const audit = service.exposure_audit || null;
  return {
    measured: true,
    dangerous: Boolean(audit && audit.dangerous_gap),
    scope: String(exp.bind_scope || (exp.public ? 'public' : 'private')),
    authRequired: Boolean(exp.auth_required),
    summary: String((audit && audit.summary) || ''),
  };
}

/**
 * The services read from their request: null when it failed, never an empty list, so that
 * the card can tell "not read" from "none published".
 * @param {Promise<import('../../../tests/front/types/api.generated.js').ServicesPayload>} request
 */
export function readServices(request) {
  return request.then((reply) => (reply && reply.items) || [], () => null);
}

/**
 * What the services card of a project shows. `items` is null when they could not be read,
 * which is not the same as none published: the card then says so. Null when there is no card.
 * @param {Array<import('../../../tests/front/types/api.generated.js').ServiceItemJSON>|null|undefined} items
 * @returns {{unread: boolean, items: OwnService[]}|null}
 */
export function servicesCard(items) {
  if (items === null) return { unread: true, items: [] };
  const published = (items || []).filter(
    /** @returns {s is OwnService} */
    (s) => s.own !== false && s.state === 'published');
  return published.length ? { unread: false, items: published } : null;
}
