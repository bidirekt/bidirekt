ALTER TABLE graphql_federation_directives
  DROP CONSTRAINT graphql_federation_directives_directive_check,
  ADD CONSTRAINT graphql_federation_directives_directive_check
    CHECK (directive IN ('key', 'shareable', 'inaccessible', 'external', 'override', 'provides', 'requires', 'interfaceObject', 'context', 'fromContext'));
