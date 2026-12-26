-- A made-up passkey for TS-11: a P-256 point is 65 bytes (0x04, then the two coordinates).
INSERT INTO passkeys (id, name, credential_id, public_key, sign_count, created_at)
VALUES (gen_random_uuid(), 'x', '\x01', decode('04' || repeat('ab', 64), 'hex'), 0, now());
