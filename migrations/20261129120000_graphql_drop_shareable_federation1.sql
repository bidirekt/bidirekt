DELETE FROM graphql_federation_directives WHERE directive = 'shareable';

ALTER TABLE graphql_federation_directives
  DROP CONSTRAINT graphql_federation_directives_directive_check,
  ADD CONSTRAINT graphql_federation_directives_directive_check
    CHECK (directive IN ('key', 'inaccessible', 'external', 'override', 'provides', 'requires', 'interfaceObject', 'context', 'fromContext'));

ALTER TABLE graphql_graph_members
  DROP COLUMN federation1;
