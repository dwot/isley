-- Flowering type and cannabinoid content of a strain (#101).
-- fast_flowering, 1 or 0, marks a photoperiod strain that finishes early
-- (an F1 of a photoperiod and an autoflower). With autoflower it gives the
-- flowering type: autoflower = auto, else fast_flowering = fast, else
-- photoperiod. The two are never both 1.
-- thc_* and cbd_* are percentages, NULL when unknown. With only one of min
-- and max set, that is the value.
ALTER TABLE strain ADD COLUMN fast_flowering INTEGER NOT NULL DEFAULT 0;
ALTER TABLE strain ADD COLUMN thc_min DOUBLE PRECISION;
ALTER TABLE strain ADD COLUMN thc_max DOUBLE PRECISION;
ALTER TABLE strain ADD COLUMN cbd_min DOUBLE PRECISION;
ALTER TABLE strain ADD COLUMN cbd_max DOUBLE PRECISION;
