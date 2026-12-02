ALTER TABLE environments ADD COLUMN position integer;

UPDATE environments e
SET position = ordered.position
FROM (SELECT id, row_number() OVER (ORDER BY id) AS position FROM environments) ordered
WHERE e.id = ordered.id;

ALTER TABLE environments ALTER COLUMN position SET NOT NULL;

ALTER TABLE environments ADD CONSTRAINT environments_position_key UNIQUE (position) DEFERRABLE INITIALLY DEFERRED;
