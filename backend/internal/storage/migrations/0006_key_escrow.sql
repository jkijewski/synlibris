-- The API-key encryption key, wrapped with the owner's password (EXP-110).
-- The key file stays outside the shared folder; this copy lets a database
-- restored on another NAS unlock the API keys at the owner's next sign-in.
CREATE TABLE secret_escrow (
  id INTEGER PRIMARY KEY CHECK (id = 1),
  wrapped BLOB NOT NULL,     -- version, salt, nonce, AES-GCM(key) under Argon2id(password)
  key_check BLOB NOT NULL,   -- fingerprint of the wrapped key (not the key)
  updated_at TEXT NOT NULL
);
