-- Older rows keep the zero flags used by the original verifier.
ALTER TABLE identity_passkey ADD COLUMN authenticator_flags SMALLINT NOT NULL DEFAULT 0 CHECK (authenticator_flags BETWEEN 0 AND 255);
