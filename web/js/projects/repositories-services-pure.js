// @ts-check

/** @typedef {import('../../../tests/front/types/api.generated.js').OwnServiceJSON} OwnService */

/**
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
 * Ground truth: resolve to null on read failure to distinguish unread from none published.
 * @param {Promise<import('../../../tests/front/types/api.generated.js').ServicesPayload>} request
 */
export function readServices(request) {
  return request.then((reply) => (reply && reply.items) || [], () => null);
}

/**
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
