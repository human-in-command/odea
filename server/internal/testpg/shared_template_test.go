package testpg

import (
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"odea/server/db/migrations"
)

var lowercaseHex12 = regexp.MustCompile(`^[0-9a-f]{12}$`)

func TestMigrationsFingerprint(t *testing.T) {
	baseFS := fstest.MapFS{
		"000001_a.sql":     &fstest.MapFile{Data: []byte("SELECT 1;")},
		"000002_b.sql":     &fstest.MapFile{Data: []byte("SELECT 2;")},
		"README.md":        &fstest.MapFile{Data: []byte("ignored")},
		"sub/000003_c.sql": &fstest.MapFile{Data: []byte("ignored nested")},
	}

	first, err := migrationsFingerprint(baseFS)
	if err != nil {
		t.Fatalf("migrationsFingerprint(base): %v", err)
	}
	if !lowercaseHex12.MatchString(first) {
		t.Fatalf("fingerprint %q does not match 12 lowercase hex chars", first)
	}

	second, err := migrationsFingerprint(baseFS)
	if err != nil {
		t.Fatalf("migrationsFingerprint(base repeat): %v", err)
	}
	if first != second {
		t.Fatalf("fingerprint not deterministic: %q != %q", first, second)
	}

	t.Run("ignores non-sql and nested files", func(t *testing.T) {
		minimalFS := fstest.MapFS{
			"000001_a.sql": &fstest.MapFile{Data: []byte("SELECT 1;")},
			"000002_b.sql": &fstest.MapFile{Data: []byte("SELECT 2;")},
		}
		got, err := migrationsFingerprint(minimalFS)
		if err != nil {
			t.Fatalf("migrationsFingerprint(minimal): %v", err)
		}
		if got != first {
			t.Fatalf("fingerprint changed on ignored files: %q != %q", got, first)
		}
	})

	t.Run("sensitive to content change", func(t *testing.T) {
		editedFS := fstest.MapFS{
			"000001_a.sql": &fstest.MapFile{Data: []byte("SELECT 1;")},
			"000002_b.sql": &fstest.MapFile{Data: []byte("SELECT 20;")},
		}
		got, err := migrationsFingerprint(editedFS)
		if err != nil {
			t.Fatalf("migrationsFingerprint(edited): %v", err)
		}
		if got == first {
			t.Fatalf("expected content change to alter fingerprint, still %q", got)
		}
	})

	t.Run("sensitive to file rename", func(t *testing.T) {
		renamedFS := fstest.MapFS{
			"000001_a.sql":     &fstest.MapFile{Data: []byte("SELECT 1;")},
			"000002_other.sql": &fstest.MapFile{Data: []byte("SELECT 2;")},
		}
		got, err := migrationsFingerprint(renamedFS)
		if err != nil {
			t.Fatalf("migrationsFingerprint(renamed): %v", err)
		}
		if got == first {
			t.Fatalf("expected filename change to alter fingerprint, still %q", got)
		}
	})

	t.Run("sensitive to added file", func(t *testing.T) {
		addedFS := fstest.MapFS{
			"000001_a.sql": &fstest.MapFile{Data: []byte("SELECT 1;")},
			"000002_b.sql": &fstest.MapFile{Data: []byte("SELECT 2;")},
			"000003_c.sql": &fstest.MapFile{Data: []byte("SELECT 3;")},
		}
		got, err := migrationsFingerprint(addedFS)
		if err != nil {
			t.Fatalf("migrationsFingerprint(added): %v", err)
		}
		if got == first {
			t.Fatalf("expected added file to alter fingerprint, still %q", got)
		}
	})

	t.Run("no boundary ambiguity between name and content or adjacent files", func(t *testing.T) {
		leftNameContent := fstest.MapFS{
			"a.sql": &fstest.MapFile{Data: []byte(".sql")},
		}
		rightNameContent := fstest.MapFS{
			"a.sql.sql": &fstest.MapFile{Data: []byte("")},
		}
		leftFP, err := migrationsFingerprint(leftNameContent)
		if err != nil {
			t.Fatalf("migrationsFingerprint(leftNameContent): %v", err)
		}
		rightFP, err := migrationsFingerprint(rightNameContent)
		if err != nil {
			t.Fatalf("migrationsFingerprint(rightNameContent): %v", err)
		}
		if leftFP == rightFP {
			t.Fatalf("boundary collision between name and content: %q", leftFP)
		}

		singleMerged := fstest.MapFS{
			"000001_a.sql": &fstest.MapFile{Data: []byte("SELECT 1;000002_b.sqlSELECT 2;")},
		}
		mergedFP, err := migrationsFingerprint(singleMerged)
		if err != nil {
			t.Fatalf("migrationsFingerprint(singleMerged): %v", err)
		}
		if mergedFP == first {
			t.Fatalf("boundary collision between single merged file and pair: %q", mergedFP)
		}
	})

	t.Run("embedded migrations deterministic", func(t *testing.T) {
		fp1, err := migrationsFingerprint(migrations.FS)
		if err != nil {
			t.Fatalf("migrationsFingerprint(migrations.FS) 1: %v", err)
		}
		fp2, err := migrationsFingerprint(migrations.FS)
		if err != nil {
			t.Fatalf("migrationsFingerprint(migrations.FS) 2: %v", err)
		}
		if !lowercaseHex12.MatchString(fp1) || fp1 != fp2 {
			t.Fatalf("embedded fingerprint invalid or unstable: %q vs %q", fp1, fp2)
		}
	})
}

func TestSharedTemplateName(t *testing.T) {
	got := sharedTemplateName("0123456789ab")
	want := "template_agora_0123456789ab"
	if got != want {
		t.Fatalf("sharedTemplateName = %q, want %q", got, want)
	}

	fingerprint, err := migrationsFingerprint(migrations.FS)
	if err != nil {
		t.Fatalf("migrationsFingerprint(migrations.FS): %v", err)
	}
	base := sharedTemplateName(fingerprint)
	withMilestone := milestoneTemplateName(base, 9999)
	if !strings.HasSuffix(withMilestone, "_m9999") {
		t.Fatalf("milestone template name %q missing _m9999 suffix", withMilestone)
	}
	if len(withMilestone) > 63 {
		t.Fatalf("milestone template name %q exceeds PostgreSQL 63-byte identifier limit (%d)", withMilestone, len(withMilestone))
	}
}

func TestAdvisoryLockKey(t *testing.T) {
	nameA := "template_agora_0123456789ab"
	nameB := "template_agora_0123456789ac"
	nameMilestone := milestoneTemplateName(nameA, 15)

	keyA1 := advisoryLockKey(nameA)
	keyA2 := advisoryLockKey(nameA)
	if keyA1 != keyA2 {
		t.Fatalf("advisoryLockKey not deterministic: %d != %d", keyA1, keyA2)
	}

	keyB := advisoryLockKey(nameB)
	if keyA1 == keyB {
		t.Fatalf("advisoryLockKey collided for %q and %q: %d", nameA, nameB, keyA1)
	}

	keyMilestone := advisoryLockKey(nameMilestone)
	if keyA1 == keyMilestone {
		t.Fatalf("advisoryLockKey collided for %q and %q: %d", nameA, nameMilestone, keyA1)
	}
}
