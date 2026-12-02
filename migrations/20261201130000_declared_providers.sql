CREATE VIEW declared_providers AS
SELECT c.participant_id, c.id AS contract_id, r.consumed_provider AS provider
FROM contracts c
JOIN resources r ON r.participant_id = c.participant_id AND r.direction = 'consumes'
CROSS JOIN LATERAL (
  SELECT change_type
  FROM resource_versions
  WHERE resource_id = r.id AND contract_id <= c.id
  ORDER BY contract_id DESC
  LIMIT 1
) rv
WHERE rv.change_type = 'added';
