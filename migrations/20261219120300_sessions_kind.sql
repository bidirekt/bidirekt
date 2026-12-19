ALTER TABLE sessions ADD COLUMN kind text NOT NULL DEFAULT 'page' CHECK (kind IN ('page', 'refresh'));
