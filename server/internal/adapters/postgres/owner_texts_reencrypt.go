package postgres

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
)

type ownerTextTable struct {
	name     string
	fromSQL  string
	ownerSQL string
	columns  []string
}

var (
	structureVersionTexts = ownerTextTable{
		name: "structure_versions", fromSQL: "structure_versions t JOIN structures st ON st.id = t.structure_id",
		ownerSQL: "st.owner_user_id", columns: []string{"name", "purpose", "plan", "reason"},
	}
	crewTexts = ownerTextTable{
		name: "crews", fromSQL: "crews t JOIN structures st ON st.id = t.structure_id",
		ownerSQL: "st.owner_user_id", columns: []string{"name"},
	}
	structureChangeTexts = ownerTextTable{
		name: "structure_changes", fromSQL: "structure_changes t JOIN structures st ON st.id = t.structure_id",
		ownerSQL: "st.owner_user_id", columns: []string{"reason", "crew_name"},
	}
	structureAnswerTexts = ownerTextTable{
		name:     "structure_change_answers",
		fromSQL:  "structure_change_answers t JOIN structure_changes ch ON ch.id = t.change_id JOIN structures st ON st.id = ch.structure_id",
		ownerSQL: "st.owner_user_id", columns: []string{"reason"},
	}
	crewAgreementTexts = ownerTextTable{
		name: "crew_agreements", fromSQL: "crew_agreements t JOIN structures st ON st.id = t.structure_id",
		ownerSQL: "st.owner_user_id", columns: []string{"request", "why", "answer_reason"},
	}
	launchRefusalTexts = ownerTextTable{
		name: "launch_refusals", fromSQL: "launch_refusals t",
		ownerSQL: "t.owner_user_id", columns: []string{"reason"},
	}
)

func ownerTextProbeSpec(table ownerTextTable) contentProbeSpec {
	spec := contentProbeSpec{
		fromSQL: table.fromSQL, alias: "t.", scopeKind: domain.ContentScopeOwner, scopeIDExpr: table.ownerSQL,
	}
	for _, column := range table.columns {
		spec.cols = append(spec.cols, contentProbeColumn{column: column})
	}
	return spec
}

type ownerTextRow struct {
	id          int64
	ownerUserID int64
	keyID       *string
	values      []*string
}

func makeOwnerTextsBatchFn(table ownerTextTable) contentTableBatchFn {
	columns := strings.Join(table.columns, ", t.")
	hasContentSQL := fmt.Sprintf("num_nonnulls(t.%s) > 0", columns)
	assignments := make([]string, len(table.columns))
	for index, column := range table.columns {
		assignments[index] = fmt.Sprintf("%s = ($3::text[])[%d]", column, index+1)
	}
	updateSQL := fmt.Sprintf(`UPDATE %s SET content_key_id = $2, %s WHERE id = $1`, table.name, strings.Join(assignments, ", "))
	return func(
		ctx context.Context,
		querier Querier,
		target domain.ContentReencryptTarget,
		ring domain.SecretKeyRing,
		cursor contentports.ContentBatchCursor,
		limit int,
		actionableOnly bool,
	) (contentports.ContentBatchResult, error) {
		filterSQL, extraArgs := actionableContentFilterSQL("t", hasContentSQL, target, ring, actionableOnly, 3)
		var items []ownerTextRow
		if err := eachRow(ctx, querier, func(rows pgx.Rows) error {
			var item ownerTextRow
			if err := rows.Scan(&item.id, &item.ownerUserID, &item.keyID, &item.values); err != nil {
				return err
			}
			items = append(items, item)
			return nil
		}, fmt.Sprintf(`
			SELECT t.id, %s, t.content_key_id, ARRAY[t.%s]
			FROM %s
			WHERE t.id > $1%s
			ORDER BY t.id ASC
			LIMIT $2
			FOR UPDATE OF t
		`, table.ownerSQL, columns, table.fromSQL, filterSQL), append([]any{cursor.ID, limit}, extraArgs...)...); err != nil {
			return contentports.ContentBatchResult{}, fmt.Errorf("lock %s batch: %w", table.name, err)
		}
		res := contentports.ContentBatchResult{NextCursor: cursor, Scanned: len(items)}
		crypto := cryptoForReencryptTarget(target, ring)
		for _, item := range items {
			res.NextCursor.ID = item.id
			plan := planContentRow(target, ring, item.keyID, true)
			if plan == rowPlanCurrent {
				res.Current++
				continue
			}
			if err := openOwnerTexts(crypto, table, &item); err != nil {
				res.Unreadable++
				continue
			}
			if plan == rowPlanVerifyCurrent {
				res.Current++
				continue
			}
			if err := sealOwnerTexts(crypto, table, &item); err != nil {
				return res, err
			}
			if _, err := querier.Exec(ctx, updateSQL, item.id, item.keyID, item.values); err != nil {
				return res, fmt.Errorf("update %s %d: %w", table.name, item.id, err)
			}
			recordReencryptPlanOutcome(&res, plan)
		}
		return res, nil
	}
}

func openOwnerTexts(crypto contentCrypto, table ownerTextTable, item *ownerTextRow) error {
	for index, column := range table.columns {
		plain, err := crypto.readOptionalContentTextPtr(domain.OwnerContentScope(table.name, column, item.ownerUserID), item.keyID, item.values[index])
		if err != nil {
			return fmt.Errorf("open %s.%s %d: %w", table.name, column, item.id, err)
		}
		item.values[index] = plain
	}
	return nil
}

func sealOwnerTexts(crypto contentCrypto, table ownerTextTable, item *ownerTextRow) error {
	item.keyID = nil
	for index, column := range table.columns {
		sealed, keyID, err := crypto.sealOptionalContentTextPtr(domain.OwnerContentScope(table.name, column, item.ownerUserID), item.values[index])
		if err != nil {
			return fmt.Errorf("seal %s.%s %d: %w", table.name, column, item.id, err)
		}
		item.values[index] = sealed
		if keyID != nil {
			item.keyID = keyID
		}
	}
	return nil
}
