ALTER TABLE compatibility_checks
  DROP CONSTRAINT compatibility_checks_participant_id_fkey,
  ADD CONSTRAINT compatibility_checks_participant_id_fkey
    FOREIGN KEY (participant_id) REFERENCES participants(id) ON DELETE CASCADE,
  DROP CONSTRAINT compatibility_checks_contract_id_fkey,
  ADD CONSTRAINT compatibility_checks_contract_id_fkey
    FOREIGN KEY (contract_id) REFERENCES contracts(id) ON DELETE CASCADE;

ALTER TABLE compatibility_check_results
  DROP CONSTRAINT compatibility_check_results_check_id_fkey,
  ADD CONSTRAINT compatibility_check_results_check_id_fkey
    FOREIGN KEY (check_id) REFERENCES compatibility_checks(id) ON DELETE CASCADE,
  DROP CONSTRAINT compatibility_check_results_counterpart_participant_id_fkey,
  ADD CONSTRAINT compatibility_check_results_counterpart_participant_id_fkey
    FOREIGN KEY (counterpart_participant_id) REFERENCES participants(id) ON DELETE SET NULL,
  DROP CONSTRAINT compatibility_check_results_verdict_contract_id_one_verdic_fkey,
  ADD CONSTRAINT compatibility_check_results_verdict_contract_id_one_verdic_fkey
    FOREIGN KEY (verdict_contract_id_one, verdict_contract_id_two) REFERENCES compatibility_verdicts(contract_id_one, contract_id_two) ON DELETE SET NULL;

ALTER TABLE compatibility_verdicts
  DROP CONSTRAINT compatibility_verdicts_contract_id_one_fkey,
  ADD CONSTRAINT compatibility_verdicts_contract_id_one_fkey
    FOREIGN KEY (contract_id_one) REFERENCES contracts(id) ON DELETE CASCADE,
  DROP CONSTRAINT compatibility_verdicts_contract_id_two_fkey,
  ADD CONSTRAINT compatibility_verdicts_contract_id_two_fkey
    FOREIGN KEY (contract_id_two) REFERENCES contracts(id) ON DELETE CASCADE;

ALTER TABLE contracts
  DROP CONSTRAINT contracts_participant_id_fkey,
  ADD CONSTRAINT contracts_participant_id_fkey
    FOREIGN KEY (participant_id) REFERENCES participants(id) ON DELETE CASCADE;

ALTER TABLE contract_versions
  DROP CONSTRAINT contract_versions_participant_id_fkey,
  ADD CONSTRAINT contract_versions_participant_id_fkey
    FOREIGN KEY (participant_id) REFERENCES participants(id) ON DELETE CASCADE,
  DROP CONSTRAINT contract_versions_contract_id_fkey,
  ADD CONSTRAINT contract_versions_contract_id_fkey
    FOREIGN KEY (contract_id) REFERENCES contracts(id) ON DELETE CASCADE;

ALTER TABLE current_deployments
  DROP CONSTRAINT current_deployments_participant_id_fkey,
  ADD CONSTRAINT current_deployments_participant_id_fkey
    FOREIGN KEY (participant_id) REFERENCES participants(id) ON DELETE CASCADE,
  DROP CONSTRAINT current_deployments_contract_id_fkey,
  ADD CONSTRAINT current_deployments_contract_id_fkey
    FOREIGN KEY (contract_id) REFERENCES contracts(id) ON DELETE CASCADE;

ALTER TABLE deployments
  DROP CONSTRAINT deployments_participant_id_fkey,
  ADD CONSTRAINT deployments_participant_id_fkey
    FOREIGN KEY (participant_id) REFERENCES participants(id) ON DELETE CASCADE;

ALTER TABLE schemas
  DROP CONSTRAINT schemas_participant_id_fkey,
  ADD CONSTRAINT schemas_participant_id_fkey
    FOREIGN KEY (participant_id) REFERENCES participants(id) ON DELETE CASCADE;

ALTER TABLE schema_versions
  DROP CONSTRAINT schema_versions_schema_id_fkey,
  ADD CONSTRAINT schema_versions_schema_id_fkey
    FOREIGN KEY (schema_id) REFERENCES schemas(id) ON DELETE CASCADE,
  DROP CONSTRAINT schema_versions_contract_id_fkey,
  ADD CONSTRAINT schema_versions_contract_id_fkey
    FOREIGN KEY (contract_id) REFERENCES contracts(id) ON DELETE CASCADE;

ALTER TABLE fields
  DROP CONSTRAINT fields_schema_id_fkey,
  ADD CONSTRAINT fields_schema_id_fkey
    FOREIGN KEY (schema_id) REFERENCES schemas(id) ON DELETE CASCADE;

ALTER TABLE field_versions
  DROP CONSTRAINT field_versions_field_id_fkey,
  ADD CONSTRAINT field_versions_field_id_fkey
    FOREIGN KEY (field_id) REFERENCES fields(id) ON DELETE CASCADE,
  DROP CONSTRAINT field_versions_contract_id_fkey,
  ADD CONSTRAINT field_versions_contract_id_fkey
    FOREIGN KEY (contract_id) REFERENCES contracts(id) ON DELETE CASCADE;

ALTER TABLE resources
  DROP CONSTRAINT resources_participant_id_fkey,
  ADD CONSTRAINT resources_participant_id_fkey
    FOREIGN KEY (participant_id) REFERENCES participants(id) ON DELETE CASCADE;

ALTER TABLE resource_versions
  DROP CONSTRAINT resource_versions_resource_id_fkey,
  ADD CONSTRAINT resource_versions_resource_id_fkey
    FOREIGN KEY (resource_id) REFERENCES resources(id) ON DELETE CASCADE,
  DROP CONSTRAINT resource_versions_contract_id_fkey,
  ADD CONSTRAINT resource_versions_contract_id_fkey
    FOREIGN KEY (contract_id) REFERENCES contracts(id) ON DELETE CASCADE;

ALTER TABLE resource_bodies
  DROP CONSTRAINT resource_bodies_resource_id_fkey,
  ADD CONSTRAINT resource_bodies_resource_id_fkey
    FOREIGN KEY (resource_id) REFERENCES resources(id) ON DELETE CASCADE,
  DROP CONSTRAINT resource_bodies_contract_id_fkey,
  ADD CONSTRAINT resource_bodies_contract_id_fkey
    FOREIGN KEY (contract_id) REFERENCES contracts(id) ON DELETE CASCADE,
  DROP CONSTRAINT resource_bodies_schema_id_fkey,
  ADD CONSTRAINT resource_bodies_schema_id_fkey
    FOREIGN KEY (schema_id) REFERENCES schemas(id) ON DELETE CASCADE;

ALTER TABLE rest_resources
  DROP CONSTRAINT rest_resources_resource_id_protocol_fkey,
  ADD CONSTRAINT rest_resources_resource_id_protocol_fkey
    FOREIGN KEY (resource_id, protocol) REFERENCES resources(id, protocol) ON DELETE CASCADE;

ALTER TABLE graphql_resources
  DROP CONSTRAINT graphql_resources_resource_id_protocol_fkey,
  ADD CONSTRAINT graphql_resources_resource_id_protocol_fkey
    FOREIGN KEY (resource_id, protocol) REFERENCES resources(id, protocol) ON DELETE CASCADE;

ALTER TABLE graphql_type_info
  DROP CONSTRAINT graphql_type_info_contract_id_fkey,
  ADD CONSTRAINT graphql_type_info_contract_id_fkey
    FOREIGN KEY (contract_id) REFERENCES contracts(id) ON DELETE CASCADE;

ALTER TABLE graphql_root_types
  DROP CONSTRAINT graphql_root_types_contract_id_fkey,
  ADD CONSTRAINT graphql_root_types_contract_id_fkey
    FOREIGN KEY (contract_id) REFERENCES contracts(id) ON DELETE CASCADE;

ALTER TABLE graphql_federation_directives
  DROP CONSTRAINT graphql_federation_directives_contract_id_fkey,
  ADD CONSTRAINT graphql_federation_directives_contract_id_fkey
    FOREIGN KEY (contract_id) REFERENCES contracts(id) ON DELETE CASCADE;

ALTER TABLE graphql_graph_members
  DROP CONSTRAINT graphql_graph_members_contract_id_fkey,
  ADD CONSTRAINT graphql_graph_members_contract_id_fkey
    FOREIGN KEY (contract_id) REFERENCES contracts(id) ON DELETE CASCADE;

ALTER TABLE graphql_interface_implementations
  DROP CONSTRAINT graphql_interface_implementations_contract_id_fkey,
  ADD CONSTRAINT graphql_interface_implementations_contract_id_fkey
    FOREIGN KEY (contract_id) REFERENCES contracts(id) ON DELETE CASCADE;

CREATE INDEX ON resource_bodies (resource_id);
CREATE INDEX ON resource_bodies (schema_id);
CREATE INDEX ON current_deployments (contract_id);
CREATE INDEX ON compatibility_checks (contract_id);
CREATE INDEX ON compatibility_verdicts (contract_id_two);
CREATE INDEX ON compatibility_check_results (counterpart_participant_id);
CREATE INDEX ON compatibility_check_results (verdict_contract_id_one, verdict_contract_id_two);
