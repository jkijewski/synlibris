-- ACC-020: wrong passwords are counted per device, so one device (or a web page
-- opened on it) cannot lock the owner out on the others. Rows live 24 hours.
ALTER TABLE identity_login_failure ADD COLUMN source TEXT NOT NULL DEFAULT '';
