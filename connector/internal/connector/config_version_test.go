package connector

import (
	"encoding/json"
	"testing"
)

func TestConfigVersionParityAndComparison(t *testing.T) {
	t.Run("truthiness_and_string_formatting", func(t *testing.T) {
		cases := []struct {
			name       string
			v          configVersion
			wantTruthy bool
			wantString string
		}{
			{"empty", configVersion{}, false, "None"},
			{"null", newConfigVersion([]byte("null")), false, "None"},
			{"empty_string", configVersionFromString(""), false, ""},
			{"zero_int", newConfigVersion([]byte("0")), false, "0"},
			{"zero_float", newConfigVersion([]byte("0.0")), false, "0.0"},
			{"neg_zero_float", newConfigVersion([]byte("-0.0")), false, "-0.0"},
			{"false_bool", newConfigVersion([]byte("false")), false, "False"},
			{"empty_list", newConfigVersion([]byte("[]")), false, "[]"},
			{"empty_object", newConfigVersion([]byte("{}")), false, "{}"},
			{"string_zero", configVersionFromString("0"), true, "0"},
			{"string_version", configVersionFromString("v1"), true, "v1"},
			{"positive_int", newConfigVersion([]byte("7")), true, "7"},
			{"float_whole", newConfigVersion([]byte("7.0")), true, "7.0"},
			{"float_sci", newConfigVersion([]byte("1e20")), true, "1e+20"},
			{"true_bool", newConfigVersion([]byte("true")), true, "True"},
		}
		for _, tc := range cases {
			if got := tc.v.Truthy(); got != tc.wantTruthy {
				t.Errorf("%s: Truthy() = %v, want %v", tc.name, got, tc.wantTruthy)
			}
			if got := tc.v.String(); got != tc.wantString {
				t.Errorf("%s: String() = %q, want %q", tc.name, got, tc.wantString)
			}
		}
	})

	t.Run("equal_semantics", func(t *testing.T) {
		cases := []struct {
			name string
			a, b configVersion
			want bool
		}{
			{"int_vs_string_not_equal", newConfigVersion([]byte("7")), configVersionFromString("7"), false},
			{"int_vs_float_equal", newConfigVersion([]byte("7")), newConfigVersion([]byte("7.0")), true},
			{"one_vs_true_equal", newConfigVersion([]byte("1")), newConfigVersion([]byte("true")), true},
			{"zero_vs_false_equal", newConfigVersion([]byte("0")), newConfigVersion([]byte("false")), true},
			{"null_vs_empty_equal", newConfigVersion([]byte("null")), configVersion{}, true},
			{"null_vs_empty_string_not_equal", newConfigVersion([]byte("null")), configVersionFromString(""), false},
			{"same_string_equal", configVersionFromString("9"), configVersionFromString("9"), true},
			{"different_ints_not_equal", newConfigVersion([]byte("7")), newConfigVersion([]byte("8")), false},
		}
		for _, tc := range cases {
			if got := tc.a.Equal(tc.b); got != tc.want {
				t.Errorf("%s: a.Equal(b) = %v, want %v", tc.name, got, tc.want)
			}
			if got := tc.b.Equal(tc.a); got != tc.want {
				t.Errorf("%s: b.Equal(a) = %v, want %v", tc.name, got, tc.want)
			}
		}
	})

	t.Run("extra_keys_ignored_cleanly_in_config_and_actions", func(t *testing.T) {
		cfgRaw := []byte(`{"machine":"sentinel","version":"11","tools":{"claude-code":"confirmed"},"future_nested":{"a":1},"extra_flag":true}`)
		choices, name, ver, _ := decodeConnectorConfig(cfgRaw, nil)
		if name != "sentinel" || choices["tools"]["claude-code"] != "confirmed" {
			t.Fatalf("unexpected decodeConnectorConfig result: name=%q choices=%v", name, choices)
		}
		if !ver.Equal(configVersionFromString("11")) || !ver.Truthy() || ver.String() != "11" {
			t.Fatalf("unexpected version: %q", ver.String())
		}

		actRaw := []byte(`{"actions":[],"configuration":11.0,"served_version":"0.2.0","future_field":[1,2]}`)
		cfgVer, hasCfg, served, _ := decodeConnectorActionsResponse(actRaw, nil)
		if !hasCfg || served != "0.2.0" {
			t.Fatalf("decodeConnectorActionsResponse = (%v, %q)", hasCfg, served)
		}
		if cfgVer.Equal(ver) {
			t.Fatal("numeric 11.0 from actions must not equal string \"11\" from config")
		}
		if !cfgVer.Equal(newConfigVersion([]byte("11"))) {
			t.Fatal("numeric 11.0 must equal numeric 11")
		}
		if got, err := json.Marshal(ver.String()); err != nil || string(got) != `"11"` {
			t.Fatalf("unexpected string encoding: %s %v", got, err)
		}
	})
}
