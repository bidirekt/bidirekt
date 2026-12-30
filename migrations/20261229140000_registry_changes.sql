CREATE TABLE registry_changes (
  id               bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  kind             text NOT NULL CHECK (kind IN (
                     'participant_decommissioned', 'participant_reactivated',
                     'participant_renamed', 'participant_deleted',
                     'environment_renamed', 'environment_deleted')),
  participant_id   bigint NULL REFERENCES participants(id) ON DELETE SET NULL,
  participant_name text NULL,
  environment_id   bigint NULL REFERENCES environments(id) ON DELETE SET NULL,
  environment_name text NULL,
  new_name         text NULL,
  created_at       timestamptz NOT NULL DEFAULT now(),
  CHECK ((participant_name IS NOT NULL) = (kind LIKE 'participant%')),
  CHECK ((environment_name IS NOT NULL) = (kind LIKE 'environment%'
    OR kind IN ('participant_decommissioned', 'participant_reactivated'))),
  CHECK ((new_name IS NOT NULL) = (kind LIKE '%renamed'))
);
CREATE INDEX ON registry_changes (created_at DESC);
CREATE INDEX ON registry_changes (participant_id);
CREATE INDEX ON registry_changes (environment_id);
