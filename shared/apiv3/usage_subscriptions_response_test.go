package apiv3

import (
	"reflect"
	"strings"
	"testing"
)

func TestUsageSubscriptionsResponseExcludesSensitiveAndHumanOnlyFields(t *testing.T) {
	forbidden := []string{
		"address", "email", "login", "handle", "key", "token", "secret",
		"amount", "money", "cost", "price", "usd", "currency", "balance",
		"machine", "host",
		"session", "handoff", "lineage", "estimate", "forecast",
	}
	var walk func(typ reflect.Type, path string)
	walk = func(typ reflect.Type, path string) {
		for typ.Kind() == reflect.Pointer || typ.Kind() == reflect.Slice || typ.Kind() == reflect.Array {
			typ = typ.Elem()
		}
		if typ.Kind() != reflect.Struct {
			return
		}
		for i := 0; i < typ.NumField(); i++ {
			field := typ.Field(i)
			jsonTag := strings.Split(field.Tag.Get("json"), ",")[0]
			fieldPath := path + "." + field.Name
			if jsonTag != "" {
				fieldPath += "(" + jsonTag + ")"
			}
			lowerField := strings.ToLower(field.Name)
			lowerTag := strings.ToLower(jsonTag)
			for _, bad := range forbidden {
				if bad == "key" && (lowerField == "quotakey" || lowerTag == "quota_key") {
					continue
				}
				if strings.Contains(lowerField, bad) || strings.Contains(lowerTag, bad) {
					t.Fatalf("forbidden field %q matched %q in UsageSubscriptionsResponse", fieldPath, bad)
				}
			}
			walk(field.Type, fieldPath)
		}
	}
	walk(reflect.TypeOf(UsageSubscriptionsResponse{}), "UsageSubscriptionsResponse")
}
