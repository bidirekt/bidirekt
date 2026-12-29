package integration_test

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// The tables a participant's deletion reaches: its own and, following each cascade, the ones that point to them.
const participantDeleteRulesReachedCTE = `
	WITH RECURSIVE reached AS (
		SELECT 'participants'::regclass::oid AS table_id
		UNION
		SELECT fk.conrelid
		FROM reached
		JOIN pg_constraint fk ON fk.contype = 'f' AND fk.confrelid = reached.table_id AND fk.confdeltype = 'c'
	)
`

func (this *IntegrationSuite) listForParticipantDeleteRules(query string) []string {
	rows, err := this.Pool.Query(context.Background(), query)
	this.Require().NoError(err)
	found, err := pgx.AppendRows([]string{}, rows, pgx.RowTo[string])
	this.Require().NoError(err)

	return found
}

func (this *IntegrationSuite) TestParticipantDeleteRules_ReachEveryTableThatHoldsAParticipantsData() {
	this.Subset(this.listForParticipantDeleteRules(participantDeleteRulesReachedCTE+`SELECT table_id::regclass::text FROM reached`), []string{
		"compatibility_check_results",
		"compatibility_checks",
		"compatibility_verdicts",
		"contract_versions",
		"contracts",
		"current_deployments",
		"deployments",
		"field_versions",
		"fields",
		"graphql_federation_directives",
		"graphql_graph_members",
		"graphql_interface_implementations",
		"graphql_resources",
		"graphql_root_types",
		"graphql_type_info",
		"participants",
		"resource_bodies",
		"resource_versions",
		"resources",
		"rest_resources",
		"schema_versions",
		"schemas",
	})
}

func (this *IntegrationSuite) TestParticipantDeleteRules_NoForeignKeyToTheseTablesLacksADeleteRule() {
	this.Empty(this.listForParticipantDeleteRules(participantDeleteRulesReachedCTE + `
		SELECT fk.conrelid::regclass || '.' || fk.conname
		FROM reached
		JOIN pg_constraint fk ON fk.contype = 'f' AND fk.confrelid = reached.table_id
		WHERE fk.confdeltype NOT IN ('c', 'n')
	`))
}

func (this *IntegrationSuite) TestParticipantDeleteRules_OnlyTheCounterpartAndTheVerdictOfACheckAreSetToNull() {
	this.Equal([]string{
		"compatibility_check_results: FOREIGN KEY (counterpart_participant_id) REFERENCES participants(id) ON DELETE SET NULL",
		"compatibility_check_results: FOREIGN KEY (verdict_contract_id_one, verdict_contract_id_two) REFERENCES compatibility_verdicts(contract_id_one, contract_id_two) ON DELETE SET NULL",
	}, this.listForParticipantDeleteRules(`
		SELECT conrelid::regclass || ': ' || pg_get_constraintdef(oid)
		FROM pg_constraint
		WHERE contype = 'f' AND confdeltype = 'n'
		ORDER BY 1
	`))
}

func (this *IntegrationSuite) TestParticipantDeleteRules_EveryForeignKeyTheDeletionFollowsHasAnIndex() {
	this.Empty(this.listForParticipantDeleteRules(participantDeleteRulesReachedCTE + `
		SELECT fk.conrelid::regclass || '.' || fk.conname
		FROM reached
		JOIN pg_constraint fk ON fk.contype = 'f' AND fk.confrelid = reached.table_id
		WHERE NOT EXISTS (
			SELECT 1 FROM pg_index i
			WHERE i.indrelid = fk.conrelid AND i.indpred IS NULL AND i.indkey[0] = fk.conkey[1]
		)
	`))
}
