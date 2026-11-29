ALTER TABLE graphql_federation_directives
  ADD COLUMN override_label text NOT NULL DEFAULT '';
