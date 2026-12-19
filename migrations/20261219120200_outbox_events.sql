CREATE TABLE outbox_events (
  id               BIGSERIAL PRIMARY KEY,
  type             text NOT NULL,
  payload          jsonb NOT NULL,
  created_at       timestamptz NOT NULL DEFAULT now(),
  attempts         int NOT NULL DEFAULT 0,
  next_attempt_at  timestamptz NULL,
  processed_at     timestamptz NULL
);
