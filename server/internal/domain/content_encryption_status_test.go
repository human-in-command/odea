package domain

import (
	"slices"
	"testing"
)

func TestResolveContentEncryptionMode(t *testing.T) {
	t.Parallel()

	onMode := ContentEncryptionOn
	offMode := ContentEncryptionOff

	t.Run("brand new install with lasting key defaults on and persists", func(t *testing.T) {
		t.Parallel()
		mode, persist, err := ResolveContentEncryptionMode(false, ContentEncryptionOff, nil, false, ContentKeyLasting)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if mode != ContentEncryptionOn || persist == nil || *persist != ContentEncryptionOn {
			t.Fatalf("got (%q, %v), want (on, on)", mode, persist)
		}
	})

	t.Run("brand new install with ephemeral key stays off without persisting", func(t *testing.T) {
		t.Parallel()
		mode, persist, err := ResolveContentEncryptionMode(false, ContentEncryptionOff, nil, false, ContentKeyEphemeral)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if mode != ContentEncryptionOff || persist != nil {
			t.Fatalf("got (%q, %v), want (off, nil)", mode, persist)
		}
	})

	t.Run("existing install upgrade stays off even with lasting key", func(t *testing.T) {
		t.Parallel()
		mode, persist, err := ResolveContentEncryptionMode(false, ContentEncryptionOff, nil, true, ContentKeyLasting)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if mode != ContentEncryptionOff || persist == nil || *persist != ContentEncryptionOff {
			t.Fatalf("got (%q, %v), want (off, off)", mode, persist)
		}
	})

	t.Run("stored default on requires lasting key", func(t *testing.T) {
		t.Parallel()
		if _, _, err := ResolveContentEncryptionMode(false, ContentEncryptionOff, &onMode, true, ContentKeyEphemeral); err == nil {
			t.Fatal("expected error when stored default is on without lasting key")
		}
		mode, persist, err := ResolveContentEncryptionMode(false, ContentEncryptionOff, &onMode, true, ContentKeyLasting)
		if err != nil || mode != ContentEncryptionOn || persist != nil {
			t.Fatalf("got (%q, %v, %v), want (on, nil, nil)", mode, persist, err)
		}
	})

	t.Run("explicit env overrides stored default", func(t *testing.T) {
		t.Parallel()
		mode, persist, err := ResolveContentEncryptionMode(true, ContentEncryptionOff, &onMode, true, ContentKeyLasting)
		if err != nil || mode != ContentEncryptionOff || persist != nil {
			t.Fatalf("explicit off over stored on = (%q, %v, %v)", mode, persist, err)
		}
		mode, persist, err = ResolveContentEncryptionMode(true, ContentEncryptionOn, &offMode, true, ContentKeyLasting)
		if err != nil || mode != ContentEncryptionOn || persist != nil {
			t.Fatalf("explicit on over stored off = (%q, %v, %v)", mode, persist, err)
		}
		if _, _, err := ResolveContentEncryptionMode(true, ContentEncryptionOn, &offMode, true, ContentKeyEphemeral); err == nil {
			t.Fatal("explicit on without lasting key must fail")
		}
	})
}

func TestResolveContentReencryptTarget(t *testing.T) {
	t.Parallel()

	if got := ResolveContentReencryptTarget(ContentEncryptionOn, false); got != ContentReencryptTargetEncrypt {
		t.Fatalf("on/implicit = %q, want encrypt", got)
	}
	if got := ResolveContentReencryptTarget(ContentEncryptionOn, true); got != ContentReencryptTargetEncrypt {
		t.Fatalf("on/explicit = %q, want encrypt", got)
	}
	if got := ResolveContentReencryptTarget(ContentEncryptionOff, true); got != ContentReencryptTargetPlain {
		t.Fatalf("off/explicit = %q, want plain", got)
	}
	if got := ResolveContentReencryptTarget(ContentEncryptionOff, false); got != ContentReencryptTargetSecrets {
		t.Fatalf("off/implicit = %q, want secrets", got)
	}
}

func TestEvaluateContentEncryptionStatus(t *testing.T) {
	t.Parallel()

	t.Run("backfill in progress keeps former key unsafe until empty", func(t *testing.T) {
		t.Parallel()
		got := EvaluateContentEncryptionStatus(
			ContentEncryptionOn,
			ContentReencryptTargetEncrypt,
			ContentKeyLasting,
			"v2",
			[]string{"v1"},
			[]ContentKeyUsageCount{
				{Table: "messages", KeyID: nil, Count: 12},
				{Table: "attachments", KeyID: nil, Count: 3},
				{Table: "messages", KeyID: strPtr("v1"), Count: 5},
				{Table: "attachments", KeyID: strPtr("v1"), Count: 1},
				{Table: "threads", KeyID: strPtr("v2"), Count: 9},
				{Table: "secret_plaintexts", KeyID: strPtr("v1"), Count: 2},
			},
		)
		if got.State != ContentEncryptionStateEncrypting {
			t.Fatalf("State = %q, want encrypting", got.State)
		}
		if got.PlainRows != 12 || got.PlainAttachments != 3 {
			t.Fatalf("plain = (%d, %d), want (12, 3)", got.PlainRows, got.PlainAttachments)
		}
		if got.OldKeyRows != 7 || got.OldKeyAttachments != 1 {
			t.Fatalf("old key = (%d, %d), want (7, 1)", got.OldKeyRows, got.OldKeyAttachments)
		}
		if got.ActiveKeyRows != 9 || got.ActiveKeyAttachments != 0 {
			t.Fatalf("active = (%d, %d), want (9, 0)", got.ActiveKeyRows, got.ActiveKeyAttachments)
		}
		if got.CanRemoveFormerKeys || got.FormerKeyRemoval != FormerKeyRemovalKeep {
			t.Fatalf("removal = (%q, %v), want (keep, false)", got.FormerKeyRemoval, got.CanRemoveFormerKeys)
		}
		if len(got.FormerKeys) != 1 || got.FormerKeys[0].SafeToRemove || got.FormerKeys[0].RemainingRows != 7 || got.FormerKeys[0].RemainingAttachments != 1 {
			t.Fatalf("FormerKeys = %+v", got.FormerKeys)
		}
		if got.ReadyForDowngrade {
			t.Fatal("ReadyForDowngrade must be false when mode is on")
		}
	})

	t.Run("rotation finished marks former keys safe to remove", func(t *testing.T) {
		t.Parallel()
		got := EvaluateContentEncryptionStatus(
			ContentEncryptionOn,
			ContentReencryptTargetEncrypt,
			ContentKeyLasting,
			"v2",
			[]string{"v1", "v0"},
			[]ContentKeyUsageCount{
				{Table: "messages", KeyID: strPtr("v2"), Count: 20},
				{Table: "attachments", KeyID: strPtr("v2"), Count: 4},
				{Table: "secret_plaintexts", KeyID: strPtr("v2"), Count: 1},
			},
		)
		if got.State != ContentEncryptionStateEncrypted {
			t.Fatalf("State = %q, want encrypted", got.State)
		}
		if !got.CanRemoveFormerKeys || got.FormerKeyRemoval != FormerKeyRemovalSafe {
			t.Fatalf("removal = (%q, %v), want (safe, true)", got.FormerKeyRemoval, got.CanRemoveFormerKeys)
		}
		if len(got.FormerKeys) != 2 || !got.FormerKeys[0].SafeToRemove || !got.FormerKeys[1].SafeToRemove {
			t.Fatalf("FormerKeys = %+v", got.FormerKeys)
		}
	})

	t.Run("unknown key blocks removal and flags unknown_key state", func(t *testing.T) {
		t.Parallel()
		got := EvaluateContentEncryptionStatus(
			ContentEncryptionOn,
			ContentReencryptTargetEncrypt,
			ContentKeyLasting,
			"v2",
			[]string{"v1"},
			[]ContentKeyUsageCount{
				{Table: "messages", KeyID: strPtr("v2"), Count: 5},
				{Table: "documents", KeyID: strPtr("lost"), Count: 1},
			},
		)
		if got.State != ContentEncryptionStateUnknownKey {
			t.Fatalf("State = %q, want unknown_key", got.State)
		}
		if got.CanRemoveFormerKeys || got.FormerKeyRemoval != FormerKeyRemovalKeep {
			t.Fatalf("removal = (%q, %v), want (keep, false)", got.FormerKeyRemoval, got.CanRemoveFormerKeys)
		}
		if !slices.Equal(got.UnknownKeyIDs, []string{"lost"}) || got.UnknownKeyItems != 1 {
			t.Fatalf("unknown = (%v, %d)", got.UnknownKeyIDs, got.UnknownKeyItems)
		}
	})

	t.Run("off mode decrypting vs ready for downgrade ignores secret_plaintexts", func(t *testing.T) {
		t.Parallel()
		decrypting := EvaluateContentEncryptionStatus(
			ContentEncryptionOff,
			ContentReencryptTargetPlain,
			ContentKeyLasting,
			"v1",
			nil,
			[]ContentKeyUsageCount{
				{Table: "messages", KeyID: nil, Count: 10},
				{Table: "messages", KeyID: strPtr("v1"), Count: 2},
				{Table: "secret_plaintexts", KeyID: strPtr("v1"), Count: 1},
			},
		)
		if decrypting.State != ContentEncryptionStateDecrypting || decrypting.ReadyForDowngrade {
			t.Fatalf("decrypting = %+v", decrypting)
		}
		if decrypting.EncryptedContentRows != 2 {
			t.Fatalf("EncryptedContentRows = %d, want 2", decrypting.EncryptedContentRows)
		}

		plain := EvaluateContentEncryptionStatus(
			ContentEncryptionOff,
			ContentReencryptTargetPlain,
			ContentKeyLasting,
			"v1",
			nil,
			[]ContentKeyUsageCount{
				{Table: "messages", KeyID: nil, Count: 12},
				{Table: "secret_plaintexts", KeyID: strPtr("v1"), Count: 1},
			},
		)
		if plain.State != ContentEncryptionStatePlain || !plain.ReadyForDowngrade {
			t.Fatalf("plain = %+v", plain)
		}
		if plain.FormerKeyRemoval != FormerKeyRemovalNone {
			t.Fatalf("FormerKeyRemoval = %q, want none", plain.FormerKeyRemoval)
		}
	})
}

func TestContentKeyTableNamesMatchesInventory(t *testing.T) {
	t.Parallel()
	tables := ContentKeyTableNames()
	if len(tables) != 36 {
		t.Fatalf("ContentKeyTableNames count = %d, want 36: %v", len(tables), tables)
	}
	if !slices.IsSorted(tables) {
		t.Fatalf("ContentKeyTableNames not sorted: %v", tables)
	}
	for _, want := range []string{"messages", "documents", "decks", "deck_rounds", "blocks", "block_versions", "block_proposals", "block_remarks", "attachments", "threads", "decisions", "actions", "handoffs", "launch_refusals", "sessions", "project_command_sets", "served_welcomes", "session_termination_requests", "structure_versions", "crews", "crew_agreements"} {
		if !slices.Contains(tables, want) {
			t.Errorf("ContentKeyTableNames missing %q", want)
		}
	}
}
