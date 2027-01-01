-- A zone's light schedule, and the leaf temperature offset VPD uses while
-- the lights are off (#313). lights_on and lights_off are "HH:MM" wall-clock
-- times in the instance time zone, both set or both NULL.
-- leaf_temp_offset_dark is in °F like leaf_temp_offset; NULL means
-- leaf_temp_offset applies around the clock.
ALTER TABLE zones ADD COLUMN lights_on TEXT;
ALTER TABLE zones ADD COLUMN lights_off TEXT;
ALTER TABLE zones ADD COLUMN leaf_temp_offset_dark REAL;
