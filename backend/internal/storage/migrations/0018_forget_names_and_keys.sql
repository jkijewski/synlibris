-- LEND-020: the name of a friend deleted earlier leaves the history too.
UPDATE audit_change SET old_json = json_remove(old_json, '$.name'), new_json = json_remove(new_json, '$.name')
  WHERE entity = 'friend' AND entity_id IN (SELECT id FROM lend_friend WHERE deleted_at IS NOT NULL);
-- NFR-070: error texts saved by earlier versions could hold (part of) an API key.
UPDATE lookup_source_state SET last_test_result = NULL, last_test_at = NULL WHERE last_test_result LIKE '%key=%';
UPDATE platform_job SET last_error = NULL WHERE last_error LIKE '%key=%';
