CREATE VIEW active_contract_versions AS
SELECT l.participant_id, l.version, l.contract_id, l.created_at
FROM latest_contract_versions l
JOIN participants p ON p.id = l.participant_id
WHERE NOT p.decommissioned;
