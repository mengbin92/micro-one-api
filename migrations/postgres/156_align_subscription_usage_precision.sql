-- The consolidated baseline retained four fractional digits despite 048.
ALTER TABLE user_subscriptions
  ALTER COLUMN daily_usage_usd TYPE NUMERIC(18,8),
  ALTER COLUMN weekly_usage_usd TYPE NUMERIC(18,8),
  ALTER COLUMN monthly_usage_usd TYPE NUMERIC(18,8);
