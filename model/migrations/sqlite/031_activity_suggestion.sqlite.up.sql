-- Watering detection (planning/moisture-watering-detection.md). A rise on
-- a plant's soil-moisture probe becomes a suggested activity the user
-- accepts, dismisses or lets expire.
--
-- No foreign keys: suggestions are derived from sensor data and can be
-- found again, so plant and sensor deletes and backup restores clear them
-- explicitly instead of having them block those operations.
CREATE TABLE activity_suggestion (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    plant_id INTEGER NOT NULL,
    sensor_id INTEGER NOT NULL,
    -- When the water went in (the start of the rise), UTC.
    detected_at DATETIME NOT NULL,
    -- 'water' or 'feed' (feed when the probe's EC rose with it).
    kind TEXT NOT NULL DEFAULT 'water',
    before_value REAL NOT NULL,
    after_value REAL NOT NULL,
    -- Suggestions within half an hour of each other, any plant, share it.
    group_key TEXT NOT NULL,
    -- pending, accepted, dismissed, matched (a logged activity covers it)
    -- or expired.
    status TEXT NOT NULL DEFAULT 'pending',
    -- The activity that accepted or matched it.
    activity_id INTEGER,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    resolved_at DATETIME
);
CREATE UNIQUE INDEX ux_activity_suggestion_rise ON activity_suggestion (plant_id, sensor_id, detected_at);
CREATE INDEX idx_activity_suggestion_status ON activity_suggestion (status, detected_at);

-- Per plant: whether its probes are watched. Only matters with a linked
-- probe and the feature switched on in Settings. 1 or 0, like strain.autoflower.
ALTER TABLE plant ADD COLUMN detect_watering INTEGER NOT NULL DEFAULT 1;
