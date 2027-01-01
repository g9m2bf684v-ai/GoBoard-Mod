-- +goose Up
-- legacy_guid preserves a V2Board/V3Board/Xboard auth_data session GUID that was
-- imported from Redis. Existing Redis fallback sessions have NULL here.
ALTER TABLE session
    ADD COLUMN legacy_guid VARCHAR(64) CHARACTER SET ascii COLLATE ascii_bin NULL AFTER audience,
    ADD UNIQUE KEY uk_session_legacy_guid (legacy_guid);

-- +goose Down
ALTER TABLE session
    DROP KEY uk_session_legacy_guid,
    DROP COLUMN legacy_guid;
