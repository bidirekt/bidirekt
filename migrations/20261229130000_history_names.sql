ALTER TABLE contract_versions
  ADD COLUMN participant_name text NULL;

ALTER TABLE deployments
  ADD COLUMN participant_name    text   NULL,
  ADD COLUMN environment_name    text   NULL,
  ADD COLUMN contract_version_id bigint NULL REFERENCES contract_versions(id);

ALTER TABLE compatibility_checks
  ADD COLUMN participant_name    text   NULL,
  ADD COLUMN contract_version_id bigint NULL REFERENCES contract_versions(id);

UPDATE contract_versions cv
SET participant_name = p.name
FROM participants p
WHERE p.id = cv.participant_id;

UPDATE deployments d
SET
  participant_name = p.name,
  environment_name = e.name,
  contract_version_id = (
    SELECT cv.id FROM contract_versions cv
    WHERE cv.participant_id = d.participant_id AND cv.version = d.version
  )
FROM participants p, environments e
WHERE p.id = d.participant_id AND e.id = d.environment_id;

UPDATE compatibility_checks c
SET
  participant_name = p.name,
  environment_name = COALESCE(c.environment_name, e.name),
  contract_version_id = (
    SELECT cv.id FROM contract_versions cv
    WHERE cv.participant_id = c.participant_id AND cv.version = c.version
  )
FROM participants p, environments e
WHERE p.id = c.participant_id AND e.id = c.environment_id;

ALTER TABLE contract_versions
  ALTER COLUMN participant_name SET NOT NULL,
  ALTER COLUMN participant_id DROP NOT NULL,
  ALTER COLUMN contract_id DROP NOT NULL,
  DROP CONSTRAINT contract_versions_participant_id_fkey,
  ADD CONSTRAINT contract_versions_participant_id_fkey
    FOREIGN KEY (participant_id) REFERENCES participants(id) ON DELETE SET NULL,
  DROP CONSTRAINT contract_versions_contract_id_fkey,
  ADD CONSTRAINT contract_versions_contract_id_fkey
    FOREIGN KEY (contract_id) REFERENCES contracts(id) ON DELETE SET NULL;

ALTER TABLE deployments
  ALTER COLUMN participant_name SET NOT NULL,
  ALTER COLUMN environment_name SET NOT NULL,
  ALTER COLUMN participant_id DROP NOT NULL,
  ALTER COLUMN environment_id DROP NOT NULL,
  DROP CONSTRAINT deployments_participant_id_fkey,
  ADD CONSTRAINT deployments_participant_id_fkey
    FOREIGN KEY (participant_id) REFERENCES participants(id) ON DELETE SET NULL,
  DROP CONSTRAINT deployments_environment_id_fkey,
  ADD CONSTRAINT deployments_environment_id_fkey
    FOREIGN KEY (environment_id) REFERENCES environments(id) ON DELETE SET NULL;

ALTER TABLE compatibility_checks
  ALTER COLUMN participant_name SET NOT NULL,
  ALTER COLUMN environment_name SET NOT NULL,
  ALTER COLUMN participant_id DROP NOT NULL,
  ALTER COLUMN contract_id DROP NOT NULL,
  ALTER COLUMN environment_id DROP NOT NULL,
  DROP CONSTRAINT compatibility_checks_participant_id_fkey,
  ADD CONSTRAINT compatibility_checks_participant_id_fkey
    FOREIGN KEY (participant_id) REFERENCES participants(id) ON DELETE SET NULL,
  DROP CONSTRAINT compatibility_checks_contract_id_fkey,
  ADD CONSTRAINT compatibility_checks_contract_id_fkey
    FOREIGN KEY (contract_id) REFERENCES contracts(id) ON DELETE SET NULL,
  DROP CONSTRAINT compatibility_checks_environment_id_fkey,
  ADD CONSTRAINT compatibility_checks_environment_id_fkey
    FOREIGN KEY (environment_id) REFERENCES environments(id) ON DELETE SET NULL;

CREATE INDEX ON contract_versions (created_at DESC);
