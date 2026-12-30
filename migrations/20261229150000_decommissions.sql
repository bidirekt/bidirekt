CREATE TABLE decommissions (
  id                bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  participant_id    bigint NOT NULL REFERENCES participants(id) ON DELETE CASCADE,
  environment_id    bigint NULL REFERENCES environments(id) ON DELETE SET NULL,
  environment_name  text NOT NULL,
  decommissioned_at timestamptz NOT NULL DEFAULT now(),
  UNIQUE (participant_id, environment_id)
);
CREATE INDEX ON decommissions (environment_id);

ALTER TABLE participants ADD COLUMN decommissioned boolean NOT NULL DEFAULT false;
