CREATE TABLE billing_quota_writebacks (
  reservation_id VARCHAR(64) PRIMARY KEY,
  user_id BIGINT NOT NULL,
  token_id BIGINT NOT NULL,
  tokens BIGINT NOT NULL,
  session_group VARCHAR(128) NOT NULL,
  session_hash VARCHAR(256) NOT NULL,
  account_id BIGINT NOT NULL,
  amount BIGINT NOT NULL,
  session_until BIGINT NOT NULL,
  next_attempt BIGINT NOT NULL
);
CREATE INDEX idx_billing_quota_writebacks_pending ON billing_quota_writebacks (next_attempt, reservation_id);
