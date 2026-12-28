package postgres

import (
	"encoding/json"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

const installationPrimaryAccountIDSQL = `(SELECT ia.tool_account_id
		FROM installation_accounts ia
		JOIN tool_accounts ta_prim ON ta_prim.id = ia.tool_account_id
		WHERE ia.installation_id = i.id AND ta_prim.ended_at IS NULL
		ORDER BY ia.is_default DESC, ia.tool_account_id ASC
		LIMIT 1)`

func installationPrimaryAccountIDSQLFor(alias string) string {
	return `(SELECT ia.tool_account_id
		FROM installation_accounts ia
		JOIN tool_accounts ta_prim ON ta_prim.id = ia.tool_account_id
		WHERE ia.installation_id = ` + alias + `.id AND ta_prim.ended_at IS NULL
		ORDER BY ia.is_default DESC, ia.tool_account_id ASC
		LIMIT 1)`
}

const installationDeclaredModelsSQL = `(SELECT jsonb_agg(m.elem)
		FROM (
			SELECT elem
			FROM installation_accounts ia
			JOIN tool_accounts ta_m ON ta_m.id = ia.tool_account_id
			CROSS JOIN LATERAL jsonb_array_elements(
				CASE WHEN jsonb_typeof(ia.models) = 'array' THEN ia.models ELSE '[]'::jsonb END
			) AS elem
			WHERE ia.installation_id = i.id AND ta_m.ended_at IS NULL
			ORDER BY ia.is_default DESC, ia.tool_account_id ASC
		) m)`

func installationDeclaredModelsRaw(accountModels, capabilities []byte) []byte {
	if raw := normalizeJSONBytes(accountModels); len(raw) > 0 {
		return raw
	}
	models := domain.ReadCapabilities(capabilities).Models
	if len(models) == 0 {
		return nil
	}
	raw, err := json.Marshal(models)
	if err != nil {
		return nil
	}
	return raw
}

func launchConsentFromColumns(kind, state *string) *apiv3.LaunchConsent {
	if kind == nil || state == nil {
		return nil
	}
	return (&apiv3.LaunchConsent{
		Kind:  apiv3.LaunchConsentKind(*kind),
		State: apiv3.LaunchConsentState(*state),
	}).Normalized()
}

func launchConsentColumns(consent *apiv3.LaunchConsent) (*string, *string) {
	clean := consent.Normalized()
	if clean == nil {
		return nil, nil
	}
	k := string(clean.Kind)
	s := string(clean.State)
	return &k, &s
}
