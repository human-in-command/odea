package auth

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	authapp "odea/server/internal/app/auth"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// The cloisonned /admin platform console: one read-only overview endpoint that
// answers everything the console needs. It is strictly sealed on the platform
// administrator (any other authenticated user receives 403 not_platform_admin),
// and it deliberately carries fleet metadata only: no thread subjects, no
// message bodies, no credentials of other accounts ever leave the server here.

// adminMachinePulseWindow matches the connector alive window used across the
// admin machine endpoints: a machine is online when one of its sessions was
// seen listening within it.
const adminMachinePulseWindow = 90 * time.Second

// requireAdminConsoleOperator resolves the caller as a UI operator, then
// requires the platform administrator flag, like the other /api/v3/admin desks
// (handlers_admin_telemetry.go keeps its own identical guard under
// requirePlatformAdmin).
func (h *handler) requireAdminConsoleOperator(r *http.Request) (domain.Actor, error) {
	actor, err := httpx.RequireUIOperator(r)
	if err != nil {
		return domain.Actor{}, err
	}
	if !domain.CanReadAdminResource(actor, domain.AdminReadAccounts) {
		return domain.Actor{}, domain.Forbidden(
			apiv3.CodeNotPlatformAdmin,
			"The administration console is restricted to the platform administrator.",
			"Authenticate as the platform administrator and retry.",
		)
	}
	return actor, nil
}

type adminConsoleOverviewJSON struct {
	System        adminConsoleSystemJSON         `json:"system"`
	Encryption    *adminConsoleEncryptionJSON    `json:"encryption,omitempty"`
	Update        adminConsoleUpdateJSON         `json:"update"`
	Users         []adminConsoleUserJSON         `json:"users"`
	Organizations []adminConsoleOrganizationJSON `json:"organizations"`
	Machines      []adminConsoleMachineJSON      `json:"machines"`
	GeneratedAt   string                         `json:"generated_at"`
	TotalUsers    int                            `json:"total_users"`
	TotalMachines int                            `json:"total_machines"`
}

type adminConsoleUpdateJSON struct {
	State        domain.UpdateCheckState  `json:"state"`
	CheckedAt    *string                  `json:"checked_at,omitempty"`
	FailingSince *string                  `json:"failing_since,omitempty"`
	Release      *adminConsoleReleaseJSON `json:"release,omitempty"`
}

type adminConsoleReleaseJSON struct {
	Version     string `json:"version"`
	PublishedAt string `json:"published_at"`
	NotesURL    string `json:"notes_url"`
}

type adminConsoleEncryptionJSON struct {
	Mode                        domain.ContentEncryptionMode          `json:"mode"`
	Target                      domain.ContentReencryptTarget         `json:"target"`
	KeyState                    domain.ContentKeyState                `json:"key_state"`
	ActiveKeyID                 string                                `json:"active_key_id"`
	State                       domain.ContentEncryptionProgressState `json:"state"`
	PlainRows                   int64                                 `json:"plain_rows"`
	PlainAttachments            int64                                 `json:"plain_attachments"`
	ActiveKeyRows               int64                                 `json:"active_key_rows"`
	ActiveKeyAttachments        int64                                 `json:"active_key_attachments"`
	OldKeyRows                  int64                                 `json:"old_key_rows"`
	OldKeyAttachments           int64                                 `json:"old_key_attachments"`
	EncryptedContentRows        int64                                 `json:"encrypted_content_rows"`
	EncryptedContentAttachments int64                                 `json:"encrypted_content_attachments"`
	UnknownKeyItems             int64                                 `json:"unknown_key_items"`
	UnknownKeyIDs               []string                              `json:"unknown_key_ids"`
	FormerKeys                  []adminConsoleFormerKeyJSON           `json:"former_keys"`
	FormerKeyRemoval            domain.FormerKeyRemovalState          `json:"former_key_removal"`
	CanRemoveFormerKeys         bool                                  `json:"can_remove_former_keys"`
	ReadyForDowngrade           bool                                  `json:"ready_for_downgrade"`
}

type adminConsoleFormerKeyJSON struct {
	KeyID                string `json:"key_id"`
	RemainingRows        int64  `json:"remaining_rows"`
	RemainingAttachments int64  `json:"remaining_attachments"`
	SafeToRemove         bool   `json:"safe_to_remove"`
}

type adminConsoleSystemJSON struct {
	Version            string `json:"version"`
	Commit             string `json:"commit"`
	DBOK               bool   `json:"db_ok"`
	ActiveSessions     int64  `json:"active_sessions"`
	ActiveMachines     int64  `json:"active_machines"`
	PendingEnrollments int64  `json:"pending_enrollments"`
	// UnknownMigrations: the database is newer than this server.
	UnknownMigrations []string `json:"unknown_migrations,omitempty"`
}

type adminConsoleUserJSON struct {
	ID            int64                  `json:"id"`
	Login         string                 `json:"login"`
	DisplayName   string                 `json:"display_name"`
	PlatformAdmin bool                   `json:"platform_admin"`
	Kind          domain.AccountKind     `json:"kind"`
	State         domain.OrgAccountState `json:"state"`
	MachineCount  int64                  `json:"machine_count"`
	SessionCount  int64                  `json:"session_count"`
	CreatedAt     string                 `json:"created_at"`
}

type adminConsoleOrganizationJSON struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	MemberCount int64  `json:"member_count"`
	TeamCount   int64  `json:"team_count"`
}

type adminConsoleMachineJSON struct {
	Name       string  `json:"name"`
	OwnerLogin string  `json:"owner_login"`
	OwnerName  string  `json:"owner_name"`
	Online     bool    `json:"online"`
	Retired    bool    `json:"retired"`
	LastSeenAt *string `json:"last_seen_at"`
}

func (h *handler) handleAdminConsoleOverview(w http.ResponseWriter, r *http.Request) {
	if _, err := h.requireAdminConsoleOperator(r); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	now := h.deps.Clock.Now().UTC()
	pulseCutoff := now.Add(-adminMachinePulseWindow)

	var ov authapp.AdminConsoleOverview
	if h.deps.Auth != nil {
		var err error
		if ov, err = h.deps.Auth.GetAdminConsoleOverview(r.Context(), now, pulseCutoff); err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
	}

	system := adminConsoleSystemJSON{
		Version:            trimOrDefault(h.deps.Version, "dev"),
		Commit:             trimOrDefault(h.deps.Commit, "dev"),
		DBOK:               ov.System.DBOK,
		ActiveSessions:     ov.System.ActiveSessions,
		ActiveMachines:     ov.System.ActiveMachines,
		PendingEnrollments: ov.System.PendingEnrollments,
		UnknownMigrations:  h.deps.UnknownMigrations,
	}

	users := make([]adminConsoleUserJSON, 0, len(ov.Users))
	for _, u := range ov.Users {
		users = append(users, adminConsoleUserJSON{
			ID:            u.ID,
			Login:         u.Login,
			DisplayName:   u.DisplayName,
			PlatformAdmin: u.PlatformAdmin,
			Kind:          u.Kind,
			State:         domain.OrgAccountState(u.State),
			MachineCount:  u.MachineCount,
			SessionCount:  u.SessionCount,
			CreatedAt:     u.CreatedAt.UTC().Format(time.RFC3339Nano),
		})
	}

	organizations := make([]adminConsoleOrganizationJSON, 0, len(ov.Organizations))
	for _, org := range ov.Organizations {
		organizations = append(organizations, adminConsoleOrganizationJSON{
			ID:          org.ID,
			Name:        org.Name,
			MemberCount: org.MemberCount,
			TeamCount:   org.TeamCount,
		})
	}

	machines := make([]adminConsoleMachineJSON, 0, len(ov.Machines))
	for _, m := range ov.Machines {
		machines = append(machines, adminConsoleMachineJSON{
			Name:       m.Name,
			OwnerLogin: m.OwnerLogin,
			OwnerName:  m.OwnerName,
			Online:     m.Online,
			Retired:    m.Retired,
			LastSeenAt: httpx.NullableTimeStr(m.LastSeenAt),
		})
	}

	httpx.WriteJSON(w, http.StatusOK, adminConsoleOverviewJSON{
		System:        system,
		Encryption:    adminConsoleEncryptionFromDomain(ov.Encryption),
		Update:        h.adminConsoleUpdate(r.Context()),
		Users:         users,
		Organizations: organizations,
		Machines:      machines,
		GeneratedAt:   now.Format(time.RFC3339Nano),
		TotalUsers:    len(users),
		TotalMachines: len(machines),
	})
}

func (h *handler) adminConsoleUpdate(ctx context.Context) adminConsoleUpdateJSON {
	if h.deps.UpdateStatus == nil {
		return adminConsoleUpdateJSON{State: domain.UpdateCheckDisabled}
	}
	status, err := h.deps.UpdateStatus(ctx)
	if err != nil {
		h.deps.Logger.WarnContext(ctx, "read update status", slog.String("error", err.Error()))
	}
	out := adminConsoleUpdateJSON{
		State:        status.State,
		CheckedAt:    knownInstant(status.CheckedAt),
		FailingSince: knownInstant(status.FailingSince),
	}
	if release := status.Release; release != nil {
		out.Release = &adminConsoleReleaseJSON{
			Version:     release.Version,
			PublishedAt: release.PublishedAt.UTC().Format(time.RFC3339Nano),
			NotesURL:    release.NotesURL,
		}
	}
	return out
}

func knownInstant(t time.Time) *string {
	if t.IsZero() {
		return nil
	}
	return httpx.NullableTimeStr(&t)
}

func adminConsoleEncryptionFromDomain(status *domain.ContentEncryptionStatus) *adminConsoleEncryptionJSON {
	if status == nil {
		return nil
	}
	unknownKeyIDs := status.UnknownKeyIDs
	if unknownKeyIDs == nil {
		unknownKeyIDs = []string{}
	}
	formerKeys := make([]adminConsoleFormerKeyJSON, 0, len(status.FormerKeys))
	for _, item := range status.FormerKeys {
		formerKeys = append(formerKeys, adminConsoleFormerKeyJSON{
			KeyID:                item.KeyID,
			RemainingRows:        item.RemainingRows,
			RemainingAttachments: item.RemainingAttachments,
			SafeToRemove:         item.SafeToRemove,
		})
	}
	return &adminConsoleEncryptionJSON{
		Mode:                        status.Mode,
		Target:                      status.Target,
		KeyState:                    status.KeyState,
		ActiveKeyID:                 status.ActiveKeyID,
		State:                       status.State,
		PlainRows:                   status.PlainRows,
		PlainAttachments:            status.PlainAttachments,
		ActiveKeyRows:               status.ActiveKeyRows,
		ActiveKeyAttachments:        status.ActiveKeyAttachments,
		OldKeyRows:                  status.OldKeyRows,
		OldKeyAttachments:           status.OldKeyAttachments,
		EncryptedContentRows:        status.EncryptedContentRows,
		EncryptedContentAttachments: status.EncryptedContentAttachments,
		UnknownKeyItems:             status.UnknownKeyItems,
		UnknownKeyIDs:               unknownKeyIDs,
		FormerKeys:                  formerKeys,
		FormerKeyRemoval:            status.FormerKeyRemoval,
		CanRemoveFormerKeys:         status.CanRemoveFormerKeys,
		ReadyForDowngrade:           status.ReadyForDowngrade,
	}
}

func trimOrDefault(raw, fallback string) string {
	if v := strings.TrimSpace(raw); v != "" {
		return v
	}
	return fallback
}
