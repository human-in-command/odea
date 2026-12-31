package main

import (
	"bytes"
	"context"
	"strings"
	"testing"

	authapp "odea/server/internal/app/auth"
	"odea/server/internal/domain"
)

func TestRecoverCommand(t *testing.T) {
	database := "postgres://db.invalid/odea"
	for name, tc := range map[string]struct {
		args    []string
		env     map[string]string
		refusal error
		want    int
		printed []string
	}{
		"public address": {args: []string{"--login", "alice"}, env: map[string]string{"ODEA_DATABASE_URL": database, "ODEA_PUBLIC_URL": "https://odea.example.test/"},
			want: recoverDone, printed: []string{"https://odea.example.test/#access=secret-token"}},
		"no public address": {args: []string{"--login", "alice"}, env: map[string]string{"ODEA_DATABASE_URL": database},
			want: recoverDone, printed: []string{placeholderAddress + "/#access=secret-token", "replace " + placeholderAddress}},
		"unknown login": {args: []string{"--login", "nobody"}, env: map[string]string{"ODEA_DATABASE_URL": database},
			refusal: domain.UnknownRecoveryLogin("nobody"), want: recoverRefused, printed: []string{`No account has the login "nobody".`}},
		"no login":    {env: map[string]string{"ODEA_DATABASE_URL": database}, want: recoverBadConfig, printed: []string{"usage:"}},
		"no database": {args: []string{"--login", "alice"}, want: recoverBadConfig, printed: []string{"ODEA_DATABASE_URL"}},
	} {
		var out bytes.Buffer
		fake := func(_ context.Context, _ config, login string) (authapp.CreatedAccessLink, error) {
			return authapp.CreatedAccessLink{Login: login, Token: "secret-token"}, tc.refusal
		}
		code := runRecover(context.Background(), tc.args, func(key string) string { return tc.env[key] }, fake, &out, &out)
		if code != tc.want {
			t.Errorf("%s: exit = %d, want %d (%s)", name, code, tc.want, out.String())
		}
		for _, text := range tc.printed {
			if !strings.Contains(out.String(), text) {
				t.Errorf("%s: output lacks %q: %s", name, text, out.String())
			}
		}
		if tc.want != recoverDone && strings.Contains(out.String(), "secret-token") {
			t.Errorf("%s: a refused recovery printed a link", name)
		}
	}
}
