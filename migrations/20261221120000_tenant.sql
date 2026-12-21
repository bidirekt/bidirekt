CREATE TABLE tenant (
  uuid       uuid PRIMARY KEY,
  singleton  boolean NOT NULL DEFAULT true UNIQUE CHECK (singleton)
);
