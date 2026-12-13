-- Maps a client install's requested keys to leased device ids.
-- grant_key is "remap:<oldDeviceId>" or "alloc:<clientKey>".
-- Retrying the same key returns the same new_device_id.

CREATE TABLE IF NOT EXISTS device_grants (
  install_id    TEXT NOT NULL,
  grant_key     TEXT NOT NULL,
  new_device_id INTEGER NOT NULL CHECK (new_device_id BETWEEN 0 AND 255),
  PRIMARY KEY (install_id, grant_key)
);

CREATE UNIQUE INDEX IF NOT EXISTS idx_device_grants_device
  ON device_grants(new_device_id);
