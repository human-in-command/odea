// Distinct from legacy agora-shell so sw-removal.js never purges this cache.
const PREFIX = 'odea-racine';
const PAGE = '/';
// Offline fallback matching web/js/**/*.js (enforced by tests/front/architecture.test.mjs).
const MODULES = [
  'activity/activity-pure.js',
  'activity/activity-threads-pure.js',
  'activity/activity.js',
  'admin/admin-commands-pure.js',
  'admin/admin-conduct-pure.js',
  'admin/admin-console-pure.js',
  'admin/admin-console.js',
  'admin/admin-logins.js',
  'admin/admin.js',
  'admin/logins-pure.js',
  'admin/passkeys-pure.js',
  'app.js',
  'attachments/attachments-cards.js',
  'attachments/attachments-carrier-pure.js',
  'attachments/attachments-composer.js',
  'attachments/attachments-media.js',
  'attachments/attachments-pure.js',
  'attachments/attachments-types-pure.js',
  'attachments/attachments.js',
  'composer/composer.js',
  'composer/markdown-pure.js',
  'composer/message-length-pure.js',
  'composer/presets-ui.js',
  'composer/quote-pure.js',
  'composer/shortcuts-pure.js',
  'composer/sketch-board-pure.js',
  'composer/sketch-gestures.js',
  'composer/sketch-palette.js',
  'composer/sketch-pure.js',
  'composer/sketch-render.js',
  'composer/sketch-text-field.js',
  'composer/sketch.js',
  'core/anchor-pure.js',
  'core/catalog.js',
  'core/change-pure.js',
  'core/context-filter-pure.js',
  'core/context-filter.js',
  'core/core-dom.js',
  'core/core-ident.js',
  'core/core-pure.js',
  'core/core.js',
  'core/dialog-pure.js',
  'core/dialog.js',
  'core/filter-bar-pure.js',
  'core/filter-bar.js',
  'core/formats-pure.js',
  'core/layout-pure.js',
  'core/layouts.js',
  'core/menu-pure.js',
  'core/menu.js',
  'core/paths-pure.js',
  'core/poll-pure.js',
  'core/poll.js',
  'core/reconnect-pure.js',
  'core/refs-pure.js',
  'core/session-values-pure.js',
  'core/sse-pure.js',
  'core/sse.js',
  'core/telemetry-parse-pure.js',
  'core/telemetry-pure.js',
  'core/telemetry.js',
  'core/tints-pure.js',
  'core/tools.js',
  'core/unread-pure.js',
  'decks/decks-anchors-pure.js',
  'decks/decks-answer-pure.js',
  'decks/decks-attachments-pure.js',
  'decks/decks-blocks-pure.js',
  'decks/decks-choices-pure.js',
  'decks/decks-fields-pure.js',
  'decks/decks-filing-pure.js',
  'decks/decks-merge-pure.js',
  'decks/decks-page-drafts.js',
  'decks/decks-phone-pure.js',
  'decks/decks-proposals-pure.js',
  'decks/decks-pure.js',
  'decks/decks-readonly-pure.js',
  'decks/decks-remark-send.js',
  'decks/decks-remarks-pure.js',
  'decks/decks-review-pure.js',
  'decks/decks-round-pure.js',
  'decks/decks-screen-actions.js',
  'decks/decks-screen-answer.js',
  'decks/decks-screen-block-modal.js',
  'decks/decks-screen-card-head.js',
  'decks/decks-screen-card-passages.js',
  'decks/decks-screen-card.js',
  'decks/decks-screen-content.js',
  'decks/decks-screen-decide.js',
  'decks/decks-screen-dialogs.js',
  'decks/decks-screen-draw.js',
  'decks/decks-screen-keys.js',
  'decks/decks-screen-left.js',
  'decks/decks-screen-mobile.js',
  'decks/decks-screen-nav.js',
  'decks/decks-screen-read.js',
  'decks/decks-screen-remarks.js',
  'decks/decks-screen-review.js',
  'decks/decks-screen-shared.js',
  'decks/decks-screen-table.js',
  'decks/decks-screen-top.js',
  'decks/decks-screen-upload.js',
  'decks/decks-screen-work.js',
  'decks/decks-screen.js',
  'decks/decks-table-pure.js',
  'decks/decks-version-pure.js',
  'documents/all-documents-basics-pure.js',
  'documents/all-documents-batch-pure.js',
  'documents/all-documents-dates-pure.js',
  'documents/all-documents-events.js',
  'documents/all-documents-groups-pure.js',
  'documents/all-documents-keys-pure.js',
  'documents/all-documents-pure.js',
  'documents/all-documents-unread.js',
  'documents/all-documents-view.js',
  'documents/all-documents.js',
  'documents/document-card.js',
  'documents/documents-erase-pure.js',
  'documents/documents-layer-return.js',
  'documents/documents-names-pure.js',
  'documents/documents-paths-pure.js',
  'documents/documents-pure.js',
  'documents/documents-rail-store.js',
  'documents/documents-remarks.js',
  'documents/documents-screen-pure.js',
  'documents/documents-screen-views.js',
  'documents/documents-screen.js',
  'documents/documents-thread-pure.js',
  'documents/documents.js',
  'events/events-documents-pure.js',
  'events/events-lifecycle-pure.js',
  'events/events-notices-pure.js',
  'events/events-pure.js',
  'events/events-shared-pure.js',
  'events/handoff-events-pure.js',
  'for-you/auto-answers-pure.js',
  'for-you/auto-answers.js',
  'for-you/for-you-alerts.js',
  'for-you/for-you-card-dress.js',
  'for-you/for-you-card.js',
  'for-you/for-you-deck-pure.js',
  'for-you/for-you-deck.js',
  'for-you/for-you-filter.js',
  'for-you/for-you-frieze-pure.js',
  'for-you/for-you-frieze.js',
  'for-you/for-you-governance.js',
  'for-you/for-you-images-pure.js',
  'for-you/for-you-motion-pure.js',
  'for-you/for-you-motion.js',
  'for-you/for-you-ops.js',
  'for-you/for-you-paint-pure.js',
  'for-you/for-you-past-card.js',
  'for-you/for-you-permission.js',
  'for-you/for-you-post.js',
  'for-you/for-you-pure.js',
  'for-you/for-you-questions.js',
  'for-you/for-you-refresh-pure.js',
  'for-you/for-you-rows.js',
  'for-you/for-you-sections-pure.js',
  'for-you/for-you-send-pure.js',
  'for-you/for-you-shape-pure.js',
  'for-you/for-you-shape.js',
  'for-you/for-you-shared.js',
  'for-you/for-you-swipe-pure.js',
  'for-you/for-you-swipe.js',
  'for-you/for-you-sys.js',
  'for-you/for-you-threads.js',
  'for-you/for-you.js',
  'i18n/i18n-admin-pure.js',
  'i18n/i18n-auto-answers-pure.js',
  'i18n/i18n-decks-pure.js',
  'i18n/i18n-decks-work-pure.js',
  'i18n/i18n-documents-pure.js',
  'i18n/i18n-events-pure.js',
  'i18n/i18n-for-you-ops-pure.js',
  'i18n/i18n-for-you-pure.js',
  'i18n/i18n-gateway-pure.js',
  'i18n/i18n-machines-ops-pure.js',
  'i18n/i18n-machines-pure.js',
  'i18n/i18n-messages-pure.js',
  'i18n/i18n-network-panels-pure.js',
  'i18n/i18n-network-pure.js',
  'i18n/i18n-participants-pure.js',
  'i18n/i18n-partition-pure.js',
  'i18n/i18n-people-pure.js',
  'i18n/i18n-pure.js',
  'i18n/i18n-reactions-pure.js',
  'i18n/i18n-readers-pure.js',
  'i18n/i18n-repositories-pure.js',
  'i18n/i18n-session-actions-pure.js',
  'i18n/i18n-shell-pure.js',
  'i18n/i18n-subscriptions-pure.js',
  'i18n/i18n-threads-pure.js',
  'i18n/i18n-usage-explore-pure.js',
  'i18n/i18n-usage-pure.js',
  'i18n/i18n-wakeups-pure.js',
  'i18n/i18n.js',
  'machines/launch-consent-pure.js',
  'machines/launch-consent.js',
  'machines/machine-connect-pure.js',
  'machines/machine-connect.js',
  'machines/machines-accounts-pure.js',
  'machines/machines-board-pure.js',
  'machines/machines-cells-drawer.js',
  'machines/machines-cells-parts.js',
  'machines/machines-cells-pending.js',
  'machines/machines-cells-switches.js',
  'machines/machines-cells.js',
  'machines/machines-effort-pure.js',
  'machines/machines-inventory-types.js',
  'machines/machines-inventory.js',
  'machines/machines-list-pure.js',
  'machines/machines-mcp-pure.js',
  'machines/machines-mcp.js',
  'machines/machines-model-variants-pure.js',
  'machines/machines-models-pure.js',
  'machines/machines-participants-pure.js',
  'machines/machines-pending-pure.js',
  'machines/machines-pure.js',
  'machines/machines-redraw.js',
  'machines/machines-repos-pure.js',
  'machines/machines-session-marks-pure.js',
  'machines/machines-sheet-pure.js',
  'machines/machines-spawn-context-pure.js',
  'machines/machines-tool-version-pure.js',
  'machines/machines-tools-pure.js',
  'machines/machines-view-pure.js',
  'machines/machines-withdraw-pure.js',
  'machines/machines.js',
  'machines/tool-capabilities-pure.js',
  'machines/tool-icons.js',
  'machines/tool-sheet-pure.js',
  'machines/tool-sheet.js',
  'messages/card-signals-pure.js',
  'messages/markdown-autolink-pure.js',
  'messages/mermaid-theme-pure.js',
  'messages/message-diff-pure.js',
  'messages/messages-actions.js',
  'messages/messages-card-parts.js',
  'messages/messages-card.js',
  'messages/messages-events.js',
  'messages/messages-markdown.js',
  'messages/messages-scale.js',
  'messages/messages-stream.js',
  'messages/messages.js',
  'messages/mounting-pure.js',
  'messages/reactions-catalog-pure.js',
  'messages/reactions-pure.js',
  'messages/reactions.js',
  'messages/reply-file-pure.js',
  'messages/reply-file.js',
  'messages/secret-pure.js',
  'messages/secret.js',
  'messages/summary-flip-pure.js',
  'messages/summary-focus-sheet.js',
  'network/network-activity-pure.js',
  'network/network-arrival-pure.js',
  'network/network-arrival.js',
  'network/network-bands-pure.js',
  'network/network-bands.js',
  'network/network-birth.js',
  'network/network-bundle.js',
  'network/network-caption.js',
  'network/network-circuit-camera-pure.js',
  'network/network-circuit-camera.js',
  'network/network-circuit-layout-pure.js',
  'network/network-circuit-life.js',
  'network/network-circuit-macro-pure.js',
  'network/network-circuit-motion-pure.js',
  'network/network-circuit-names-pure.js',
  'network/network-circuit-names.js',
  'network/network-circuit-size-pure.js',
  'network/network-circuit-tidy-pure.js',
  'network/network-circuit-tidy.js',
  'network/network-circuit-towers.js',
  'network/network-circuit-tracks-pure.js',
  'network/network-circuit-tracks.js',
  'network/network-city-bases-pure.js',
  'network/network-city-batches-pure.js',
  'network/network-city-batches.js',
  'network/network-city-drop-pure.js',
  'network/network-city-heads.js',
  'network/network-city-lineage-pure.js',
  'network/network-city-lineage.js',
  'network/network-city-past-pure.js',
  'network/network-city-past.js',
  'network/network-city-pick.js',
  'network/network-city-places-pure.js',
  'network/network-city-plan-pure.js',
  'network/network-city-reroute-pure.js',
  'network/network-city-rings-pure.js',
  'network/network-city-rings.js',
  'network/network-city-rise-pure.js',
  'network/network-city-seating-pure.js',
  'network/network-city-threads-pure.js',
  'network/network-city-threads.js',
  'network/network-city-towers.js',
  'network/network-city-tracks-pure.js',
  'network/network-city-worker.js',
  'network/network-cockpit-pure.js',
  'network/network-column.js',
  'network/network-curve-pure.js',
  'network/network-curves.js',
  'network/network-electrons-pure.js',
  'network/network-electrons.js',
  'network/network-ended-pure.js',
  'network/network-envelopes.js',
  'network/network-face-mesh.js',
  'network/network-face-pure.js',
  'network/network-face.js',
  'network/network-facts.js',
  'network/network-filter-apply.js',
  'network/network-filter-counts.js',
  'network/network-filter-pure.js',
  'network/network-filter.js',
  'network/network-follow.js',
  'network/network-force-fields.js',
  'network/network-forest-activity.js',
  'network/network-forest-camera-pure.js',
  'network/network-forest-choice-pure.js',
  'network/network-forest-columns-pure.js',
  'network/network-forest-columns.js',
  'network/network-forest-data-pure.js',
  'network/network-forest-empty-pure.js',
  'network/network-forest-filter-pure.js',
  'network/network-forest-frame.js',
  'network/network-forest-gestures.js',
  'network/network-forest-heads-pure.js',
  'network/network-forest-heads.js',
  'network/network-forest-history-pure.js',
  'network/network-forest-kept-places-pure.js',
  'network/network-forest-look-pure.js',
  'network/network-forest-lots-pure.js',
  'network/network-forest-marks.js',
  'network/network-forest-messages-pure.js',
  'network/network-forest-messages.js',
  'network/network-forest-model-pure.js',
  'network/network-forest-names-pure.js',
  'network/network-forest-names.js',
  'network/network-forest-neural-canopy-pure.js',
  'network/network-forest-neural-frame.js',
  'network/network-forest-neural-hud.js',
  'network/network-forest-neural-pure.js',
  'network/network-forest-neural-shaders.js',
  'network/network-forest-neural.js',
  'network/network-forest-pick-pure.js',
  'network/network-forest-picking.js',
  'network/network-forest-places-pure.js',
  'network/network-forest-pure.js',
  'network/network-forest-rest-pure.js',
  'network/network-forest-scene.js',
  'network/network-forest-time-pure.js',
  'network/network-forest-time.js',
  'network/network-forest.js',
  'network/network-frame.js',
  'network/network-framing-pure.js',
  'network/network-g5-angles-pure.js',
  'network/network-g5-facts.js',
  'network/network-g5-glide-pure.js',
  'network/network-g5-islands-pure.js',
  'network/network-g5-layout-pure.js',
  'network/network-g5-measures-pure.js',
  'network/network-g5-perimeter-pure.js',
  'network/network-g5-pure.js',
  'network/network-g5-sharing-pure.js',
  'network/network-g5-vault-pure.js',
  'network/network-g5-window-pure.js',
  'network/network-g5.js',
  'network/network-geometries.js',
  'network/network-graph.js',
  'network/network-heat-pure.js',
  'network/network-hidden-pure.js',
  'network/network-icons.js',
  'network/network-identity-pure.js',
  'network/network-init.js',
  'network/network-islands.js',
  'network/network-labels-pure.js',
  'network/network-legend-pure.js',
  'network/network-level-shape-pure.js',
  'network/network-link-style-pure.js',
  'network/network-links.js',
  'network/network-liveliness-pure.js',
  'network/network-long-periods-pure.js',
  'network/network-loop.js',
  'network/network-metal.js',
  'network/network-monitor.js',
  'network/network-names.js',
  'network/network-one-to-one-pure.js',
  'network/network-one-to-one.js',
  'network/network-palette-pure.js',
  'network/network-palette.js',
  'network/network-panel-diff-pure.js',
  'network/network-panel-sig.js',
  'network/network-panels.js',
  'network/network-partition-paint.js',
  'network/network-partition-pure.js',
  'network/network-partition.js',
  'network/network-perimeter.js',
  'network/network-places-pure.js',
  'network/network-plates.js',
  'network/network-pointer.js',
  'network/network-pure.js',
  'network/network-release.js',
  'network/network-render-kit.js',
  'network/network-render-switch.js',
  'network/network-render-views.js',
  'network/network-rendering-choice.js',
  'network/network-renders.js',
  'network/network-repo-colors.js',
  'network/network-resumption-pure.js',
  'network/network-scene-state-pure.js',
  'network/network-scene.js',
  'network/network-session-state.js',
  'network/network-sieve.js',
  'network/network-signs-pure.js',
  'network/network-sizes-pure.js',
  'network/network-sizes.js',
  'network/network-stability-pure.js',
  'network/network-step-pure.js',
  'network/network-streams-pure.js',
  'network/network-strip-pure.js',
  'network/network-style-3d.js',
  'network/network-style.js',
  'network/network-tags.js',
  'network/network-tap-pure.js',
  'network/network-temporal-data.js',
  'network/network-temporal-pure.js',
  'network/network-temporal-reads-pure.js',
  'network/network-texts-pure.js',
  'network/network-textures.js',
  'network/network-tiers-pure.js',
  'network/network-timeline.js',
  'network/network-tips.js',
  'network/network-toolbar.js',
  'network/network-tracking.js',
  'network/network-unread-pure.js',
  'network/network-update-engine.js',
  'network/network-update-labels.js',
  'network/network-update-nodes.js',
  'network/network-update-read.js',
  'network/network-update.js',
  'network/network-view-colors-pure.js',
  'network/network-view-gestures-pure.js',
  'network/network-view-names-pure.js',
  'network/network-view-state.js',
  'network/network-viz.js',
  'network/network-zone.js',
  'network/network.js',
  'network/repo-color-picker.js',
  'participants/agent-address-pure.js',
  'participants/agent-name-pure.js',
  'participants/departure-pure.js',
  'participants/guest-presence-pure.js',
  'participants/human-presence-pure.js',
  'participants/listening-pure.js',
  'participants/model-pure.js',
  'participants/model-selection-pure.js',
  'participants/participant-picker-cards.js',
  'participants/participant-picker-catalog.js',
  'participants/participant-picker-chips.js',
  'participants/participant-picker-dom.js',
  'participants/participant-picker-folder.js',
  'participants/participant-picker-launch-ui.js',
  'participants/participant-picker-launch.js',
  'participants/participant-picker-model-select.js',
  'participants/participant-picker-models.js',
  'participants/participant-picker-offers.js',
  'participants/participant-picker-pure.js',
  'participants/participant-picker-submit.js',
  'participants/participant-picker.js',
  'participants/participants-actions.js',
  'participants/participants-gauge.js',
  'participants/participants.js',
  'participants/spawn-refusal-pure.js',
  'people/people-members.js',
  'people/people-pure.js',
  'people/people-ui.js',
  'people/people.js',
  'plans/account-quota-pure.js',
  'plans/levels-cascade-pure.js',
  'plans/levels-panel-newer-pure.js',
  'plans/levels-panel-newer.js',
  'plans/levels-panel-pure.js',
  'plans/levels-panel.js',
  'plans/plan-metering-core-pure.js',
  'plans/plan-metering-ribbon-pure.js',
  'plans/plan-metering.js',
  'plans/plans-curves.js',
  'plans/plans-model-pure.js',
  'plans/plans-popover.js',
  'plans/plans-shared.js',
  'plans/plans-tiles.js',
  'plans/plans.js',
  'plans/quota-forecast-pure.js',
  'plans/ribbon-card-pure.js',
  'plans/ribbon-quota-pure.js',
  'plans/subscription-availability-pure.js',
  'plans/subscription-models-pure.js',
  'projects/project-auto-answers-pure.js',
  'projects/project-catalog.js',
  'projects/project-mentions-pure.js',
  'projects/repositories-auto-answers.js',
  'projects/repositories-cards.js',
  'projects/repositories-catalog.js',
  'projects/repositories-color.js',
  'projects/repositories-forms.js',
  'projects/repositories-governance.js',
  'projects/repositories-machines-pure.js',
  'projects/repositories-pure.js',
  'projects/repositories-services-pure.js',
  'projects/repositories-shared.js',
  'projects/repositories-tags.js',
  'projects/repositories.js',
  'readers/readers-office.js',
  'readers/readers-ooxml-pure.js',
  'readers/readers-pptx.js',
  'readers/readers-pure.js',
  'readers/readers-shared.js',
  'readers/readers-text-archives.js',
  'readers/readers.js',
  'sessions/auto-handoff-pure.js',
  'sessions/auto-handoff.js',
  'sessions/handoff-pure.js',
  'sessions/session-actions-core.js',
  'sessions/session-actions-pure.js',
  'sessions/session-actions-strips.js',
  'sessions/session-actions.js',
  'sessions/session-answer-pure.js',
  'sessions/session-identity-pure.js',
  'sessions/session-row-pure.js',
  'sessions/session-welcome-pure.js',
  'sessions/session-welcome.js',
  'sessions/sessions-cards.js',
  'sessions/sessions-context-pure.js',
  'sessions/sessions-gauges-pure.js',
  'sessions/sessions-pure.js',
  'sessions/sessions-shared.js',
  'sessions/sessions-tables.js',
  'sessions/sessions-usage-pure.js',
  'sessions/sessions.js',
  'sessions/warm-hibernate-pure.js',
  'shell/app-auth.js',
  'shell/app-chrome.js',
  'shell/first-day-pure.js',
  'shell/popover-clamp-pure.js',
  'shell/popover-clamp.js',
  'shell/screens-pure.js',
  'shell/screens.js',
  'shell/startup-pure.js',
  'shell/state.js',
  'shell/theme-pure.js',
  'shell/theme.js',
  'subscriptions/subscriptions-drawer.js',
  'subscriptions/subscriptions-view-pure.js',
  'subscriptions/subscriptions.js',
  'theme-boot.js',
  'threads/access-pure.js',
  'threads/download-pure.js',
  'threads/gateway-pure.js',
  'threads/goal-pure.js',
  'threads/neighborhood-pure.js',
  'threads/newcomer-guide-pure.js',
  'threads/newcomer-guide.js',
  'threads/one-to-one-thread-pure.js',
  'threads/permission-pure.js',
  'threads/question-bubble-pure.js',
  'threads/share-pure.js',
  'threads/thread-cards.js',
  'threads/thread-composer.js',
  'threads/thread-filter-pure.js',
  'threads/thread-gateway.js',
  'threads/thread-head.js',
  'threads/thread-list.js',
  'threads/thread-live.js',
  'threads/thread-panels.js',
  'threads/thread-permission.js',
  'threads/thread-prefs.js',
  'threads/thread-questions.js',
  'threads/thread-quote.js',
  'threads/thread-rail.js',
  'threads/thread-refresh.js',
  'threads/thread-sections-pure.js',
  'threads/thread-send.js',
  'threads/thread-sheet-pure.js',
  'threads/thread.js',
  'usage/usage-calls-pure.js',
  'usage/usage-explore-chart-pure.js',
  'usage/usage-explore-filter.js',
  'usage/usage-explore-pure.js',
  'usage/usage-explore-rhythm.js',
  'usage/usage-explore-sessions.js',
  'usage/usage-explore-view-pure.js',
  'usage/usage-explore.js',
  'usage/usage-models-pure.js',
  'usage/usage-models.js',
  'usage/usage-quota-share-pure.js',
  'usage/usage-top-pure.js',
  'usage/usage-top.js',
  'usage/usage.js',
  'viewer/viewer-advice-pure.js',
  'viewer/viewer-deck-pane.js',
  'viewer/viewer-icons.js',
  'viewer/viewer-media.js',
  'viewer/viewer-pure.js',
  'viewer/viewer-register.js',
  'viewer/viewer-reply.js',
  'viewer/viewer-strip.js',
  'viewer/viewer.js',
  'wakeups/wakeups-display-pure.js',
  'wakeups/wakeups-display.js',
  'wakeups/wakeups-pure.js',
  'wakeups/wakeups-ui-sections.js',
  'wakeups/wakeups-ui.js',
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
const under = (filePath, p) => filePath === p || filePath.startsWith(p + '/');
const STATIC = new Set([...SHELL, ...VENDOR]);

// SW restarts clear globals; falls back to the single surviving odea-racine-* cache.
let myCache = null;
// Reset per navigation so reloads never stay pinned to an older version; shared by subresources.
let versionPromise = null;
// Single-flight precache promise so concurrent requests do not download the shell multiple times.
let preload = null;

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
  readModules = (v.modules || []).filter((f) => f.startsWith(JS) && f.endsWith('.js'));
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

async function currentCache() {
  for (;;) {
    const name = PREFIX + '-' + (await frontVersion());
    if (name === (await cacheName())) return caches.open(myCache);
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
      || (filePath.startsWith(JS) && filePath.endsWith('.js'))) {
    event.respondWith(serveShell(event.request, filePath));
    return;
  }
  // The SSE stream must bypass the SW: no respondWith keeps it on the network (#2544).
  if (filePath === '/api/v3/ui/events') return;
  if (under(filePath, '/api') || under(filePath, '/v2'))
    // Network-only: never cache API responses.
    event.respondWith(fetch(event.request));
});
