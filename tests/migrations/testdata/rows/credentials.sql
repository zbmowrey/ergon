-- A made-up credential for TS-11: the owner's, with a 12-character prefix, one scope and a hex
-- SHA-256 (the made-up generic row is a credential of system with none, which 0011 refuses).
INSERT INTO credentials (id, actor, name, scopes, prefix, secret_hash, created_at, created_by, expires_at)
VALUES (
    gen_random_uuid(), '00000000-0000-4000-8000-000000000002', 'x', '{read}', 'ergon_xxxxxx', repeat('a', 64), now(),
    '00000000-0000-4000-8000-000000000002', now() + interval '1 day'
);
