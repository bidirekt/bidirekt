ALTER TABLE graphql_federation_directives
  ADD COLUMN context_name text NOT NULL DEFAULT '',
  ADD COLUMN context_field text NOT NULL DEFAULT '',
  DROP CONSTRAINT graphql_federation_directives_pkey,
  ADD PRIMARY KEY (contract_id, coordinate, directive, fields, context_name);
