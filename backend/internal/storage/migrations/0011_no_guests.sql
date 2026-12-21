-- Guest accounts are withdrawn (FAM-030, FAM-060): someone
-- who borrows is a friend in the lending list, with no account.
-- Existing guest accounts are removed: phones unpaired, name and contact
-- details deleted. The role CHECK still lists 'guest' so the table need not be
-- rebuilt; the code never creates one.
DELETE FROM identity_device WHERE user_id IN (SELECT id FROM identity_user WHERE role = 'guest');
DELETE FROM identity_pairing_code WHERE user_id IN (SELECT id FROM identity_user WHERE role = 'guest');
DELETE FROM identity_session WHERE user_id IN (SELECT id FROM identity_user WHERE role = 'guest');
UPDATE identity_user
   SET name = 'removed account', email = NULL, phone = NULL, role = 'member',
       deleted_at = COALESCE(deleted_at, strftime('%Y-%m-%dT%H:%M:%SZ', 'now')),
       updated_at = strftime('%Y-%m-%dT%H:%M:%SZ', 'now')
 WHERE role = 'guest';
