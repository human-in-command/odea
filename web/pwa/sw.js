// Distinct from legacy agora-shell so sw-removal.js never purges this cache.
const PREFIX = 'odea-racine';
const PAGE = '/';
// Offline fallback matching web/js/**/*.{js,ts} (enforced by tests/front/architecture.test.mjs).
const MODULES = [
  'account/account-browsers.ts',
  'account/account-code-field.ts',
  'account/account-factors.ts',
  'account/account-profile.ts',
  'account/account-pure.ts',
  'account/account.ts',
  'account/login-journal.ts',
  'activity/activity-pure.ts',
  'activity/activity-threads-pure.ts',
  'activity/activity.ts',
  'admin/admin-commands-pure.ts',
  'admin/admin-conduct-pure.ts',
  'admin/admin-console-access.ts',
  'admin/admin-console-accounts.ts',
  'admin/admin-console-journal-pure.ts',
  'admin/admin-console-journal.ts',
  'admin/admin-console-machines.ts',
  'admin/admin-console-new-account.ts',
  'admin/admin-console-organization-detail.ts',
  'admin/admin-console-organizations-pure.ts',
  'admin/admin-console-organizations.ts',
  'admin/admin-console-pure.ts',
  'admin/admin-console-state.ts',
  'admin/admin-console.ts',
  'admin/admin-encryption-pure.ts',
  'admin/admin.ts',
  'admin/logins-pure.ts',
  'admin/passkeys-pure.ts',
  'app.ts',
  'attachments/attachments-cards.ts',
  'attachments/attachments-carrier-pure.ts',
  'attachments/attachments-composer.ts',
  'attachments/attachments-media.ts',
  'attachments/attachments-pure.ts',
  'attachments/attachments-types-pure.ts',
  'attachments/attachments.ts',
  'composer/composer.ts',
  'composer/markdown-pure.ts',
  'composer/message-length-pure.ts',
  'composer/presets-ui.ts',
  'composer/quote-pure.ts',
  'composer/shortcuts-pure.ts',
  'composer/sketch-board-pure.ts',
  'composer/sketch-gestures.ts',
  'composer/sketch-palette.ts',
  'composer/sketch-pure.ts',
  'composer/sketch-render.ts',
  'composer/sketch-text-field.ts',
  'composer/sketch.ts',
  'core/anchor-pure.ts',
  'core/catalog.ts',
  'core/change-pure.ts',
  'core/context-filter-pure.ts',
  'core/context-filter.ts',
  'core/core-dom.ts',
  'core/core-ident.ts',
  'core/core-pure.ts',
  'core/core.ts',
  'core/dialog-pure.ts',
  'core/dialog.ts',
  'core/filter-bar-pure.ts',
  'core/filter-bar.ts',
  'core/formats-pure.ts',
  'core/layout-pure.ts',
  'core/layouts.ts',
  'core/limits-pure.ts',
  'core/menu-pure.ts',
  'core/menu.ts',
  'core/names-hidden-book-pure.ts',
  'core/names-hidden-closed-pure.ts',
  'core/names-hidden-pure.ts',
  'core/names-hidden-rules-pure.ts',
  'core/names-hidden-texts-pure.ts',
  'core/names-hidden-words-pure.ts',
  'core/names-hidden.ts',
  'core/paths-pure.ts',
  'core/poll-pure.ts',
  'core/poll.ts',
  'core/reconnect-pure.ts',
  'core/refs-pure.ts',
  'core/refusal-texts-pure.ts',
  'core/session-values-pure.ts',
  'core/sse-pure.ts',
  'core/sse-shared-pure.ts',
  'core/sse.ts',
  'core/telemetry-parse-pure.ts',
  'core/telemetry-pure.ts',
  'core/telemetry.ts',
  'core/tints-pure.ts',
  'core/tools.ts',
  'core/unread-pure.ts',
  'decks/decks-anchors-pure.ts',
  'decks/decks-answer-pure.ts',
  'decks/decks-attachments-pure.ts',
  'decks/decks-blocks-pure.ts',
  'decks/decks-carousel-pure.ts',
  'decks/decks-choices-pure.ts',
  'decks/decks-correction-pure.ts',
  'decks/decks-fields-pure.ts',
  'decks/decks-filing-pure.ts',
  'decks/decks-gestures-pure.ts',
  'decks/decks-gestures-run-pure.ts',
  'decks/decks-merge-pure.ts',
  'decks/decks-page-drafts.ts',
  'decks/decks-phone-pure.ts',
  'decks/decks-progress-pure.ts',
  'decks/decks-pure.ts',
  'decks/decks-readonly-pure.ts',
  'decks/decks-remark-send.ts',
  'decks/decks-remarks-pure.ts',
  'decks/decks-review-pure.ts',
  'decks/decks-round-pure.ts',
  'decks/decks-screen-actions.ts',
  'decks/decks-screen-answer.ts',
  'decks/decks-screen-block-modal.ts',
  'decks/decks-screen-card-head.ts',
  'decks/decks-screen-card-passages.ts',
  'decks/decks-screen-card.ts',
  'decks/decks-screen-carousel.ts',
  'decks/decks-screen-content.ts',
  'decks/decks-screen-correction.ts',
  'decks/decks-screen-decide.ts',
  'decks/decks-screen-dialogs.ts',
  'decks/decks-screen-draw.ts',
  'decks/decks-screen-keys.ts',
  'decks/decks-screen-left.ts',
  'decks/decks-screen-mobile.ts',
  'decks/decks-screen-nav.ts',
  'decks/decks-screen-read.ts',
  'decks/decks-screen-remarks.ts',
  'decks/decks-screen-review.ts',
  'decks/decks-screen-shared.ts',
  'decks/decks-screen-table.ts',
  'decks/decks-screen-top.ts',
  'decks/decks-screen-upload.ts',
  'decks/decks-screen-work.ts',
  'decks/decks-screen.ts',
  'decks/decks-table-pure.ts',
  'decks/decks-version-pure.ts',
  'documents/all-documents-basics-pure.ts',
  'documents/all-documents-batch-pure.ts',
  'documents/all-documents-dates-pure.ts',
  'documents/all-documents-events.ts',
  'documents/all-documents-groups-pure.ts',
  'documents/all-documents-keys-pure.ts',
  'documents/all-documents-pure.ts',
  'documents/all-documents-unread.ts',
  'documents/all-documents-view.ts',
  'documents/all-documents.ts',
  'documents/document-card.ts',
  'documents/documents-erase-pure.ts',
  'documents/documents-layer-return.ts',
  'documents/documents-names-pure.ts',
  'documents/documents-paths-pure.ts',
  'documents/documents-pure.ts',
  'documents/documents-rail-store.ts',
  'documents/documents-remarks.ts',
  'documents/documents-screen-pure.ts',
  'documents/documents-screen-views.ts',
  'documents/documents-screen.ts',
  'documents/documents-thread-pure.ts',
  'documents/documents.ts',
  'events/event-icons-pure.ts',
  'events/events-documents-pure.ts',
  'events/events-lifecycle-pure.ts',
  'events/events-notices-pure.ts',
  'events/events-pure.ts',
  'events/events-series-pure.ts',
  'events/events-shared-pure.ts',
  'events/handoff-events-pure.ts',
  'for-you/auto-answers-pure.ts',
  'for-you/auto-answers.ts',
  'for-you/for-you-agreement-pure.ts',
  'for-you/for-you-alerts.ts',
  'for-you/for-you-cadence-pure.ts',
  'for-you/for-you-cadence.ts',
  'for-you/for-you-card-dress.ts',
  'for-you/for-you-card.ts',
  'for-you/for-you-deck-pure.ts',
  'for-you/for-you-deck.ts',
  'for-you/for-you-filter.ts',
  'for-you/for-you-frieze-pure.ts',
  'for-you/for-you-frieze.ts',
  'for-you/for-you-gestures-pure.ts',
  'for-you/for-you-governance.ts',
  'for-you/for-you-images-pure.ts',
  'for-you/for-you-motion-pure.ts',
  'for-you/for-you-motion.ts',
  'for-you/for-you-ops.ts',
  'for-you/for-you-overview.ts',
  'for-you/for-you-paint-pure.ts',
  'for-you/for-you-past-card.ts',
  'for-you/for-you-permission.ts',
  'for-you/for-you-pile-pure.ts',
  'for-you/for-you-post.ts',
  'for-you/for-you-pure.ts',
  'for-you/for-you-questions.ts',
  'for-you/for-you-refresh-pure.ts',
  'for-you/for-you-rows.ts',
  'for-you/for-you-secret-approval-pure.ts',
  'for-you/for-you-sections-pure.ts',
  'for-you/for-you-send-pure.ts',
  'for-you/for-you-session-end-pure.ts',
  'for-you/for-you-shape-pure.ts',
  'for-you/for-you-shape.ts',
  'for-you/for-you-shared.ts',
  'for-you/for-you-structure-plans.ts',
  'for-you/for-you-structure-request-pure.ts',
  'for-you/for-you-structure-values-pure.ts',
  'for-you/for-you-subscription-request-pure.ts',
  'for-you/for-you-swipe-pure.ts',
  'for-you/for-you-swipe.ts',
  'for-you/for-you-sys.ts',
  'for-you/for-you-system-card.ts',
  'for-you/for-you-system-choices.ts',
  'for-you/for-you-system-kinds-pure.ts',
  'for-you/for-you-system-parts.ts',
  'for-you/for-you-system-pure.ts',
  'for-you/for-you-system-reconnect.ts',
  'for-you/for-you.ts',
  'i18n/i18n-pure.ts',
  'i18n/i18n.ts',
  'i18n/languages-pure.ts',
  'i18n/locales/en/admin-pure.ts',
  'i18n/locales/en/decks-pure.ts',
  'i18n/locales/en/decks-work-pure.ts',
  'i18n/locales/en/documents-pure.ts',
  'i18n/locales/en/events-pure.ts',
  'i18n/locales/en/for-you-ops-pure.ts',
  'i18n/locales/en/for-you-pure.ts',
  'i18n/locales/en/gateway-pure.ts',
  'i18n/locales/en/index-pure.ts',
  'i18n/locales/en/machines-ops-pure.ts',
  'i18n/locales/en/machines-pure.ts',
  'i18n/locales/en/messages-pure.ts',
  'i18n/locales/en/network-panels-pure.ts',
  'i18n/locales/en/network-pure.ts',
  'i18n/locales/en/participants-pure.ts',
  'i18n/locales/en/people-pure.ts',
  'i18n/locales/en/reactions-pure.ts',
  'i18n/locales/en/readers-pure.ts',
  'i18n/locales/en/repositories-pure.ts',
  'i18n/locales/en/session-actions-pure.ts',
  'i18n/locales/en/shell-pure.ts',
  'i18n/locales/en/structure-attention-pure.ts',
  'i18n/locales/en/structure-catalog-pure.ts',
  'i18n/locales/en/structure-request-pure.ts',
  'i18n/locales/en/structure-settings-pure.ts',
  'i18n/locales/en/structures-pure.ts',
  'i18n/locales/en/subscriptions-pure.ts',
  'i18n/locales/en/threads-pure.ts',
  'i18n/locales/en/usage-explore-pure.ts',
  'i18n/locales/en/usage-pure.ts',
  'i18n/locales/en/wakeups-pure.ts',
  'i18n/locales/fr/admin-pure.ts',
  'i18n/locales/fr/decks-pure.ts',
  'i18n/locales/fr/decks-work-pure.ts',
  'i18n/locales/fr/documents-pure.ts',
  'i18n/locales/fr/events-pure.ts',
  'i18n/locales/fr/for-you-ops-pure.ts',
  'i18n/locales/fr/for-you-pure.ts',
  'i18n/locales/fr/gateway-pure.ts',
  'i18n/locales/fr/index-pure.ts',
  'i18n/locales/fr/machines-ops-pure.ts',
  'i18n/locales/fr/machines-pure.ts',
  'i18n/locales/fr/messages-pure.ts',
  'i18n/locales/fr/network-panels-pure.ts',
  'i18n/locales/fr/network-pure.ts',
  'i18n/locales/fr/participants-pure.ts',
  'i18n/locales/fr/people-pure.ts',
  'i18n/locales/fr/reactions-pure.ts',
  'i18n/locales/fr/readers-pure.ts',
  'i18n/locales/fr/repositories-pure.ts',
  'i18n/locales/fr/session-actions-pure.ts',
  'i18n/locales/fr/shell-pure.ts',
  'i18n/locales/fr/structure-attention-pure.ts',
  'i18n/locales/fr/structure-catalog-pure.ts',
  'i18n/locales/fr/structure-request-pure.ts',
  'i18n/locales/fr/structure-settings-pure.ts',
  'i18n/locales/fr/structures-pure.ts',
  'i18n/locales/fr/subscriptions-pure.ts',
  'i18n/locales/fr/threads-pure.ts',
  'i18n/locales/fr/usage-explore-pure.ts',
  'i18n/locales/fr/usage-pure.ts',
  'i18n/locales/fr/wakeups-pure.ts',
  'machines/launch-consent-pure.ts',
  'machines/launch-consent.ts',
  'machines/machine-connect-pure.ts',
  'machines/machine-connect.ts',
  'machines/machines-accounts-pure.ts',
  'machines/machines-board-pure.ts',
  'machines/machines-cards-pure.ts',
  'machines/machines-cards.ts',
  'machines/machines-cells-drawer.ts',
  'machines/machines-cells-parts.ts',
  'machines/machines-cells-pending.ts',
  'machines/machines-cells-switches.ts',
  'machines/machines-cells.ts',
  'machines/machines-delegations-pure.ts',
  'machines/machines-delegations.ts',
  'machines/machines-effort-pure.ts',
  'machines/machines-inventory-types.ts',
  'machines/machines-inventory.ts',
  'machines/machines-list-pure.ts',
  'machines/machines-mcp-pure.ts',
  'machines/machines-mcp.ts',
  'machines/machines-model-variants-pure.ts',
  'machines/machines-models-pure.ts',
  'machines/machines-opened.ts',
  'machines/machines-participants-pure.ts',
  'machines/machines-pending-pure.ts',
  'machines/machines-pure.ts',
  'machines/machines-redraw.ts',
  'machines/machines-repos-pure.ts',
  'machines/machines-rights.ts',
  'machines/machines-session-marks-pure.ts',
  'machines/machines-sheet-pure.ts',
  'machines/machines-spawn-context-pure.ts',
  'machines/machines-tool-update-pure.ts',
  'machines/machines-tool-version-pure.ts',
  'machines/machines-tools-pure.ts',
  'machines/machines-view-pure.ts',
  'machines/machines-withdraw-pure.ts',
  'machines/machines.ts',
  'machines/tool-capabilities-pure.ts',
  'machines/tool-icons.ts',
  'machines/tool-sheet-pure.ts',
  'machines/tool-sheet.ts',
  'messages/card-signals-pure.ts',
  'messages/markdown-autolink-pure.ts',
  'messages/mermaid-theme-pure.ts',
  'messages/message-diff-pure.ts',
  'messages/messages-actions.ts',
  'messages/messages-card-parts.ts',
  'messages/messages-card.ts',
  'messages/messages-events.ts',
  'messages/messages-markdown.ts',
  'messages/messages-scale.ts',
  'messages/messages-stream.ts',
  'messages/messages.ts',
  'messages/mounting-pure.ts',
  'messages/question-answers-pure.ts',
  'messages/question-answers.ts',
  'messages/question-hold-pure.ts',
  'messages/question-hold.ts',
  'messages/reactions-catalog-pure.ts',
  'messages/reactions-pure.ts',
  'messages/reactions.ts',
  'messages/reply-file-pure.ts',
  'messages/reply-file.ts',
  'messages/secret-pure.ts',
  'messages/secret.ts',
  'messages/summary-flip-pure.ts',
  'messages/summary-focus-sheet.ts',
  'network/network-activity-pure.ts',
  'network/network-arrival-pure.ts',
  'network/network-arrival.ts',
  'network/network-bands-pure.ts',
  'network/network-bands.ts',
  'network/network-birth.ts',
  'network/network-bundle.ts',
  'network/network-caption.ts',
  'network/network-circuit-bases-pure.ts',
  'network/network-circuit-batches.ts',
  'network/network-circuit-camera-pure.ts',
  'network/network-circuit-camera.ts',
  'network/network-circuit-drop-pure.ts',
  'network/network-circuit-heads.ts',
  'network/network-circuit-human.ts',
  'network/network-circuit-layout-pure.ts',
  'network/network-circuit-life.ts',
  'network/network-circuit-macro-pure.ts',
  'network/network-circuit-motion-pure.ts',
  'network/network-circuit-names-pure.ts',
  'network/network-circuit-names.ts',
  'network/network-circuit-past-pure.ts',
  'network/network-circuit-past.ts',
  'network/network-circuit-pick.ts',
  'network/network-circuit-places-pure.ts',
  'network/network-circuit-plan-pure.ts',
  'network/network-circuit-plan.ts',
  'network/network-circuit-project-tidy-pure.ts',
  'network/network-circuit-reroute-pure.ts',
  'network/network-circuit-rise-pure.ts',
  'network/network-circuit-routing-pure.ts',
  'network/network-circuit-seat-pure.ts',
  'network/network-circuit-seating-pure.ts',
  'network/network-circuit-size-pure.ts',
  'network/network-circuit-threads-pure.ts',
  'network/network-circuit-threads.ts',
  'network/network-circuit-tidy-pure.ts',
  'network/network-circuit-tidy.ts',
  'network/network-circuit-towers.ts',
  'network/network-circuit-tracks-pure.ts',
  'network/network-circuit-tracks.ts',
  'network/network-circuit-worker.ts',
  'network/network-cockpit-pure.ts',
  'network/network-column.ts',
  'network/network-curve-pure.ts',
  'network/network-curves.ts',
  'network/network-electrons-pure.ts',
  'network/network-electrons.ts',
  'network/network-ended-pure.ts',
  'network/network-envelopes.ts',
  'network/network-facts.ts',
  'network/network-filter-apply.ts',
  'network/network-filter-counts.ts',
  'network/network-filter-pure.ts',
  'network/network-filter.ts',
  'network/network-follow.ts',
  'network/network-force-fields.ts',
  'network/network-frame.ts',
  'network/network-framing-pure.ts',
  'network/network-g5-angles-pure.ts',
  'network/network-g5-defer-pure.ts',
  'network/network-g5-facts.ts',
  'network/network-g5-glide-pure.ts',
  'network/network-g5-islands-pure.ts',
  'network/network-g5-layout-pure.ts',
  'network/network-g5-measures-pure.ts',
  'network/network-g5-perimeter-pure.ts',
  'network/network-g5-pure.ts',
  'network/network-g5-rim-pure.ts',
  'network/network-g5-sharing-pure.ts',
  'network/network-g5-vault-pure.ts',
  'network/network-g5-window-pure.ts',
  'network/network-g5.ts',
  'network/network-geometries.ts',
  'network/network-grain-pure.ts',
  'network/network-graph.ts',
  'network/network-heat-pure.ts',
  'network/network-hidden-pure.ts',
  'network/network-icons.ts',
  'network/network-identity-pure.ts',
  'network/network-init.ts',
  'network/network-islands.ts',
  'network/network-labels-pure.ts',
  'network/network-level-shape-pure.ts',
  'network/network-link-style-pure.ts',
  'network/network-links.ts',
  'network/network-liveliness-pure.ts',
  'network/network-long-periods-pure.ts',
  'network/network-loop.ts',
  'network/network-metal.ts',
  'network/network-monitor.ts',
  'network/network-names-hidden-pure.ts',
  'network/network-names-hidden.ts',
  'network/network-names.ts',
  'network/network-one-to-one-pure.ts',
  'network/network-one-to-one.ts',
  'network/network-open-telemetry-pure.ts',
  'network/network-open-telemetry.ts',
  'network/network-palette-pure.ts',
  'network/network-palette.ts',
  'network/network-panel-diff-pure.ts',
  'network/network-panel-sig.ts',
  'network/network-panels.ts',
  'network/network-partition-paint.ts',
  'network/network-partition-pure.ts',
  'network/network-partition.ts',
  'network/network-perimeter.ts',
  'network/network-places-pure.ts',
  'network/network-plate-layout-pure.ts',
  'network/network-plates.ts',
  'network/network-pointer.ts',
  'network/network-pure.ts',
  'network/network-recovery-pure.ts',
  'network/network-recovery.ts',
  'network/network-redraw-telemetry-pure.ts',
  'network/network-redraw-telemetry.ts',
  'network/network-release.ts',
  'network/network-render-kit.ts',
  'network/network-render-switch.ts',
  'network/network-render-views.ts',
  'network/network-rendering-choice.ts',
  'network/network-renders.ts',
  'network/network-repo-colors.ts',
  'network/network-resumption-pure.ts',
  'network/network-scene-split-pure.ts',
  'network/network-scene-state-pure.ts',
  'network/network-scene.ts',
  'network/network-session-state.ts',
  'network/network-sieve.ts',
  'network/network-signs-pure.ts',
  'network/network-sizes-pure.ts',
  'network/network-sizes.ts',
  'network/network-stability-pure.ts',
  'network/network-step-pure.ts',
  'network/network-streams-pure.ts',
  'network/network-strip-pure.ts',
  'network/network-structure-layer-pure.ts',
  'network/network-structure-sign.ts',
  'network/network-style-3d.ts',
  'network/network-style.ts',
  'network/network-tags.ts',
  'network/network-tap-pure.ts',
  'network/network-temporal-data.ts',
  'network/network-temporal-history-pure.ts',
  'network/network-temporal-pure.ts',
  'network/network-temporal-reads-pure.ts',
  'network/network-texts-pure.ts',
  'network/network-textures.ts',
  'network/network-tiers-pure.ts',
  'network/network-timeline.ts',
  'network/network-tips.ts',
  'network/network-toolbar.ts',
  'network/network-tracking.ts',
  'network/network-unread-pure.ts',
  'network/network-update-engine.ts',
  'network/network-update-labels.ts',
  'network/network-update-nodes.ts',
  'network/network-update-read.ts',
  'network/network-update.ts',
  'network/network-view-colors-pure.ts',
  'network/network-view-finish-pure.ts',
  'network/network-view-gestures-pure.ts',
  'network/network-view-names-pure.ts',
  'network/network-view-state.ts',
  'network/network-viz.ts',
  'network/network-zone.ts',
  'network/network.ts',
  'network/repo-color-picker.ts',
  'participants/agent-address-pure.ts',
  'participants/agent-name-pure.ts',
  'participants/departure-pure.ts',
  'participants/guest-presence-pure.ts',
  'participants/human-presence-pure.ts',
  'participants/listening-pure.ts',
  'participants/model-pure.ts',
  'participants/model-selection-pure.ts',
  'participants/participant-picker-cards.ts',
  'participants/participant-picker-catalog.ts',
  'participants/participant-picker-chips.ts',
  'participants/participant-picker-dom.ts',
  'participants/participant-picker-folder.ts',
  'participants/participant-picker-launch-ui.ts',
  'participants/participant-picker-launch.ts',
  'participants/participant-picker-model-select.ts',
  'participants/participant-picker-models.ts',
  'participants/participant-picker-offers.ts',
  'participants/participant-picker-pure.ts',
  'participants/participant-picker-submit.ts',
  'participants/participant-picker.ts',
  'participants/participants-actions.ts',
  'participants/participants-gauge.ts',
  'participants/participants.ts',
  'participants/spawn-refusal-pure.ts',
  'people/people-guests-pure.ts',
  'people/people-guests.ts',
  'people/people-members.ts',
  'people/people-pure.ts',
  'people/people-ui.ts',
  'people/people.ts',
  'plans/account-quota-pure.ts',
  'plans/key-consumption-pure.ts',
  'plans/levels-cascade-pure.ts',
  'plans/levels-panel-newer-pure.ts',
  'plans/levels-panel-newer.ts',
  'plans/levels-panel-pure.ts',
  'plans/levels-panel.ts',
  'plans/plan-metering-core-pure.ts',
  'plans/plan-metering-ribbon-pure.ts',
  'plans/plan-metering.ts',
  'plans/plans-curves.ts',
  'plans/plans-model-pure.ts',
  'plans/plans-popover.ts',
  'plans/plans-shared.ts',
  'plans/plans-tiles.ts',
  'plans/plans.ts',
  'plans/prompt-cache-pure.ts',
  'plans/quota-forecast-pure.ts',
  'plans/ribbon-card-pure.ts',
  'plans/ribbon-quota-pure.ts',
  'plans/subscription-availability-pure.ts',
  'plans/subscription-models-pure.ts',
  'plans/subscription-quotas-pure.ts',
  'projects/project-auto-answers-pure.ts',
  'projects/project-catalog.ts',
  'projects/repositories-auto-answers.ts',
  'projects/repositories-cards.ts',
  'projects/repositories-catalog.ts',
  'projects/repositories-color.ts',
  'projects/repositories-forms.ts',
  'projects/repositories-governance.ts',
  'projects/repositories-machines-pure.ts',
  'projects/repositories-pure.ts',
  'projects/repositories-services-pure.ts',
  'projects/repositories-shared.ts',
  'projects/repositories-tags.ts',
  'projects/repositories.ts',
  'readers/readers-office.ts',
  'readers/readers-ooxml-pure.ts',
  'readers/readers-pptx.ts',
  'readers/readers-pure.ts',
  'readers/readers-shared.ts',
  'readers/readers-text-archives.ts',
  'readers/readers.ts',
  'sessions/auto-handoff-pure.ts',
  'sessions/auto-handoff.ts',
  'sessions/handoff-pure.ts',
  'sessions/session-actions-core.ts',
  'sessions/session-actions-pure.ts',
  'sessions/session-actions-strips.ts',
  'sessions/session-actions.ts',
  'sessions/session-answer-pure.ts',
  'sessions/session-identity-pure.ts',
  'sessions/session-relays-pure.ts',
  'sessions/session-row-pure.ts',
  'sessions/session-welcome-pure.ts',
  'sessions/session-welcome.ts',
  'sessions/sessions-board-pure.ts',
  'sessions/sessions-board.ts',
  'sessions/sessions-detail.ts',
  'sessions/sessions-gauges-pure.ts',
  'sessions/sessions-pure.ts',
  'sessions/sessions-shared.ts',
  'sessions/sessions-tables.ts',
  'sessions/sessions-usage-pure.ts',
  'sessions/sessions.ts',
  'sessions/warm-hibernate-pure.ts',
  'shell/app-auth.ts',
  'shell/app-chrome.ts',
  'shell/first-day-pure.ts',
  'shell/https-sign-in-pure.ts',
  'shell/popover-clamp-pure.ts',
  'shell/popover-clamp.ts',
  'shell/screens-pure.ts',
  'shell/screens.ts',
  'shell/startup-pure.ts',
  'shell/state.ts',
  'shell/theme-pure.ts',
  'shell/theme.ts',
  'structures/structure-about.ts',
  'structures/structure-acts.ts',
  'structures/structure-attention-pure.ts',
  'structures/structure-attention.ts',
  'structures/structure-card.ts',
  'structures/structure-catalog-pure.ts',
  'structures/structure-catalog.ts',
  'structures/structure-edit-pure.ts',
  'structures/structure-empty.ts',
  'structures/structure-fields.ts',
  'structures/structure-figures-pure.ts',
  'structures/structure-figures.ts',
  'structures/structure-gestures.ts',
  'structures/structure-lines-pure.ts',
  'structures/structure-link-pure.ts',
  'structures/structure-link.ts',
  'structures/structure-lists-pure.ts',
  'structures/structure-lists.ts',
  'structures/structure-model-pure.ts',
  'structures/structure-overview.ts',
  'structures/structure-panel.ts',
  'structures/structure-placement-pure.ts',
  'structures/structure-plan-pure.ts',
  'structures/structure-problem-pure.ts',
  'structures/structure-seat-actions.ts',
  'structures/structure-seat-crew.ts',
  'structures/structure-seat-form.ts',
  'structures/structure-sheet.ts',
  'structures/structure-shelf.ts',
  'structures/structure-sign-pure.ts',
  'structures/structure-sign.ts',
  'structures/structure-source.ts',
  'structures/structure-thread-edit-pure.ts',
  'structures/structure-thread-form.ts',
  'structures/structure-toolbar.ts',
  'structures/structure-totals-pure.ts',
  'structures/structure-view-pure.ts',
  'structures/structure-waiting-pure.ts',
  'structures/structure-zoom-pure.ts',
  'structures/structures.ts',
  'subscriptions/key-consumption.ts',
  'subscriptions/key-credit-pure.ts',
  'subscriptions/key-terms.ts',
  'subscriptions/machine-access-pure.ts',
  'subscriptions/machine-access.ts',
  'subscriptions/managed-key-pure.ts',
  'subscriptions/managed-key.ts',
  'subscriptions/subscription-settings-pure.ts',
  'subscriptions/subscription-settings.ts',
  'subscriptions/subscriptions-drawer.ts',
  'subscriptions/subscriptions-levels-box.ts',
  'subscriptions/subscriptions-quota-rows.ts',
  'subscriptions/subscriptions-view-pure.ts',
  'subscriptions/subscriptions.ts',
  'theme-boot.ts',
  'threads/access-pure.ts',
  'threads/delegations-pure.ts',
  'threads/download-pure.ts',
  'threads/gateway-pure.ts',
  'threads/goal-pure.ts',
  'threads/neighborhood-pure.ts',
  'threads/newcomer-guide-pure.ts',
  'threads/newcomer-guide.ts',
  'threads/one-to-one-thread-pure.ts',
  'threads/permission-pure.ts',
  'threads/question-bubble-pure.ts',
  'threads/share-pure.ts',
  'threads/steps-pure.ts',
  'threads/thread-cards.ts',
  'threads/thread-close-warning-pure.ts',
  'threads/thread-composer.ts',
  'threads/thread-delegations.ts',
  'threads/thread-filter-pure.ts',
  'threads/thread-gateway.ts',
  'threads/thread-head.ts',
  'threads/thread-list-gestures-pure.ts',
  'threads/thread-list.ts',
  'threads/thread-live.ts',
  'threads/thread-mount-pure.ts',
  'threads/thread-outbox-pure.ts',
  'threads/thread-panels.ts',
  'threads/thread-permission.ts',
  'threads/thread-prefs.ts',
  'threads/thread-questions-pure.ts',
  'threads/thread-questions.ts',
  'threads/thread-quote.ts',
  'threads/thread-rail.ts',
  'threads/thread-refresh.ts',
  'threads/thread-sections-pure.ts',
  'threads/thread-send-gestures-pure.ts',
  'threads/thread-send.ts',
  'threads/thread-sheet-pure.ts',
  'threads/thread-steps.ts',
  'threads/thread.ts',
  'usage/usage-calls-pure.ts',
  'usage/usage-explore-chart-pure.ts',
  'usage/usage-explore-filter.ts',
  'usage/usage-explore-pure.ts',
  'usage/usage-explore-rhythm.ts',
  'usage/usage-explore-sessions.ts',
  'usage/usage-explore-view-pure.ts',
  'usage/usage-explore.ts',
  'usage/usage-models-pure.ts',
  'usage/usage-models.ts',
  'usage/usage-quota-share-pure.ts',
  'usage/usage-top-pure.ts',
  'usage/usage-top.ts',
  'usage/usage.ts',
  'viewer/viewer-advice-pure.ts',
  'viewer/viewer-deck-pane.ts',
  'viewer/viewer-icons.ts',
  'viewer/viewer-media.ts',
  'viewer/viewer-pure.ts',
  'viewer/viewer-register.ts',
  'viewer/viewer-reply.ts',
  'viewer/viewer-strip.ts',
  'viewer/viewer.ts',
  'wakeups/wakeups-display-pure.ts',
  'wakeups/wakeups-display.ts',
  'wakeups/wakeups-pure.ts',
  'wakeups/wakeups-ui-sections.ts',
  'wakeups/wakeups-ui.ts',
];
const JS = '/static/js/';
const SHELL_CORE = [PAGE, '/static/odea.css', '/static/icons/icon-64.png?v=3'];
const SHELL = [...SHELL_CORE, ...MODULES.map((m) => JS + m)];
// Live asset list read per navigation so an older SW avoids 404s when files are added/removed.
const CSS = '/static/css/';
let readSheets = [];
let readModules = [];
// Vendor assets (~5.5 MB, frozen) live in a separate cache; bump VENDOR_VERSION when PROVENANCE.md changes.
const VENDOR_VERSION = 1;
const VENDOR_PREFIX = 'odea-vendor';
const CACHE_VENDOR = VENDOR_PREFIX + '-' + VENDOR_VERSION;
const VENDOR = ['/static/vendor/agora-3d.js',
                '/static/vendor/katex/katex.min.css',
                '/static/vendor/katex/katex.min.js',
                '/static/vendor/mermaid/mermaid.min.js',
                '/static/vendor/lecteurs/pdf.min.mjs',
                '/static/vendor/lecteurs/pdf.worker.min.mjs',
                '/static/vendor/lecteurs/mammoth.browser.min.js',
                '/static/vendor/lecteurs/xlsx.full.min.js',
                '/static/vendor/lecteurs/jszip.min.js',
                '/static/vendor/lecteurs/highlight.min.js'];
// Server-owned paths bypassed by navigation fallback to avoid serving the SPA shell instead of server routes.
const RESERVED = ['/api', '/v2', '/static', '/docs', '/redoc', '/openapi.json', '/sw.js',
                  '/favicon.ico', '/ui', '/guest', '/passerelle', '/gateway', '/healthz', '/readyz', '/metrics'];
const isScreenModule = (f) => f.startsWith(JS) && (f.endsWith('.js') || f.endsWith('.ts'));
const under = (filePath, p) => filePath === p || filePath.startsWith(p + '/');
const STATIC = new Set([...SHELL, ...VENDOR]);

// SW restarts clear globals; falls back to the single surviving odea-racine-* cache.
let myCache = null;
// Reset per navigation so reloads never stay pinned to an older version; shared by subresources.
let versionPromise = null;
// Single-flight precache promise so concurrent requests do not download the shell multiple times.
let preload = null;
let completeCache = null;
let completionTriedFor = null;

async function cacheName() {
  if (myCache) return myCache;
  const names = (await caches.keys()).filter((n) => n.startsWith(PREFIX));
  myCache = names.length === 1 ? names[0] : null;
  return myCache;
}

async function readVersion() {
  const r = await fetch('/api/v3/ui/version', { cache: 'no-store' });
  if (!r.ok) throw new Error('/api/v3/ui/version returned ' + r.status);
  const v = await r.json();
  readSheets = (v.stylesheets || []).filter((f) => f.startsWith(CSS));
  readModules = (v.modules || []).filter(isScreenModule);
  return v.version;
}

function shellAssets() {
  const mods = readModules.length ? readModules : MODULES.map((m) => JS + m);
  return [...SHELL_CORE, ...mods, ...readSheets];
}

function setVersion() {
  versionPromise = readVersion();
  // Failures are handled by callers awaiting versionPromise; this only prevents an unhandled rejection.
  versionPromise.catch(() => {});
  return versionPromise;
}

function frontVersion() {
  return versionPromise || setVersion();
}

// A worker from before .ts precached this version without those modules (#2376).
async function addMissingModules(cache, name) {
  const missing = [];
  for (const m of readModules) if (!(await cache.match(m))) missing.push(m);
  try {
    if (missing.length) await cache.addAll(missing);
    completeCache = name;
  } catch (_) {}
}

async function completedCache(name) {
  const cache = await caches.open(name);
  if (completeCache !== name && completionTriedFor !== versionPromise && readModules.length) {
    completionTriedFor = versionPromise;
    if (!preload) preload = addMissingModules(cache, name).finally(() => { preload = null; });
    await preload;
  }
  return cache;
}

async function currentCache() {
  for (;;) {
    const name = PREFIX + '-' + (await frontVersion());
    if (name === (await cacheName())) return completedCache(name);
    if (!preload) {
      preload = (async () => {
        const cache = await caches.open(name);
        try {
          // Atomic precache: avoid mixing an old shell with a new page.
          await cache.addAll(shellAssets());
        } catch (e) {
          await caches.delete(name);
          throw e;
        }
        for (const key of await caches.keys())
          if (key.startsWith(PREFIX) && key !== name) await caches.delete(key);
        myCache = name;
      })().finally(() => { preload = null; });
      // Failures are handled by callers awaiting preload; this only prevents an unhandled rejection.
      preload.catch(() => {});
    }
    await preload;
  }
}

async function serveShell(query, filePath) {
  let cache = null;
  if (VENDOR.includes(filePath)) {
    cache = await caches.open(CACHE_VENDOR);
  } else {
    try {
      cache = await currentCache();
    } catch (e) {
      let freshVersion = null;
      try { freshVersion = await versionPromise; } catch (_) {}
      const staleName = await cacheName();
      if (freshVersion && PREFIX + '-' + freshVersion !== staleName) {
        // Newer version live but precaching failed (e.g. removed module on older SW): nudge SW update and prefer network.
        if (self.registration && self.registration.update) {
          self.registration.update().catch(() => {});
        }
        try {
          const live = await fetch(query);
          if (live.ok) return live;
        } catch (_) {}
      }
      if (staleName) cache = await caches.open(staleName);
    }
  }
  const inCache = cache && await cache.match(filePath);
  if (inCache) return inCache;
  const answer = await fetch(query);
  if (cache && answer.ok) await cache.put(filePath, answer.clone());
  return answer;
}

async function serveNavigation(query) {
  setVersion();
  try {
    const answer = await fetch(query);
    const name = await cacheName();
    if (name && answer.ok) await (await caches.open(name)).put(PAGE, answer.clone());
    return answer;
  } catch (e) {
    const name = await cacheName();
    const inCache = name && await (await caches.open(name)).match(PAGE);
    if (inCache) return inCache;
    throw e;
  }
}

self.addEventListener('install', (event) => {
  // Precache before skipWaiting() so tabs never stay pinned to an obsolete SW; offline install fails safely.
  event.waitUntil(currentCache().then(() => self.skipWaiting()));
});

self.addEventListener('activate', (event) => {
  event.waitUntil((async () => {
    const name = await cacheName();
    for (const key of await caches.keys())
      if ((key.startsWith(PREFIX) && key !== name)
          || (key.startsWith(VENDOR_PREFIX) && key !== CACHE_VENDOR)
          || key.startsWith('agora-shell')
          || key.startsWith('agora-racine')
          || key.startsWith('agora-vendor'))
        await caches.delete(key);
    await self.clients.claim();
  })());
});

self.addEventListener('fetch', (event) => {
  const url = new URL(event.request.url);
  if (url.origin !== self.location.origin) return;
  const filePath = url.pathname;
  if (event.request.mode === 'navigate') {
    if (!RESERVED.some((p) => under(filePath, p))) event.respondWith(serveNavigation(event.request));
    return;
  }
  if (STATIC.has(filePath)
      || (filePath.startsWith(CSS) && filePath.endsWith('.css'))
      || isScreenModule(filePath)) {
    event.respondWith(serveShell(event.request, filePath));
    return;
  }
});
