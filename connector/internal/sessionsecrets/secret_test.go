package sessionsecrets

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"
)

func TestGenerateFormat(t *testing.T) {
	s, err := generate(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Reveal()) != 43 || !s.Valid() {
		t.Fatalf("unexpected secret shape (length %d)", len(s.Reveal()))
	}
	other, _ := generate(nil)
	if s == other {
		t.Fatal("two draws returned the same secret")
	}
}

func TestValidRefusesBadFormats(t *testing.T) {
	for _, v := range []string{"", "short", strings.Repeat("A", 42), strings.Repeat("A", 44), strings.Repeat("!", 43)} {
		if Secret(v).Valid() {
			t.Fatalf("%q accepted", v)
		}
	}
}

func TestGenerateRandomFailureHidesNothing(t *testing.T) {
	_, err := generate(bytes.NewReader([]byte("short")))
	if !errors.Is(err, errRandom) {
		t.Fatalf("err = %v", err)
	}
}

func TestSecretNeverPrints(t *testing.T) {
	s, _ := generate(nil)
	v := s.Reveal()
	type holder struct{ S Secret }
	var buf bytes.Buffer
	slog.New(slog.NewTextHandler(&buf, nil)).Info("x", "secret", s)
	outputs := []string{
		fmt.Sprint(s), fmt.Sprintf("%s", s), fmt.Sprintf("%v", s), fmt.Sprintf("%+v", s),
		fmt.Sprintf("%#v", s), fmt.Sprintf("%q", s), fmt.Sprintf("%x", s),
		fmt.Sprintf("%+v", holder{s}), fmt.Sprintf("%#v", holder{s}), buf.String(),
	}
	for _, o := range outputs {
		if strings.Contains(o, v) {
			t.Fatalf("a secret leaked in %q", o[:min(len(o), 20)])
		}
	}
}
