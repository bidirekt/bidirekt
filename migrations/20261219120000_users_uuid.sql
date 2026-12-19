ALTER TABLE users ADD COLUMN uuid uuid NOT NULL DEFAULT gen_random_uuid() UNIQUE;
