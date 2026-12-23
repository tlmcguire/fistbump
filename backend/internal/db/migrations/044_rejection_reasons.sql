-- Item 95: why an application stopped. rejection_reason is one id of a fixed taxonomy (NULL until the
-- person says), rejection_note is their own free text. Both are only meaningful while status is
-- 'Rejected'; the API clears them when the application moves to another stage.
ALTER TABLE applications ADD COLUMN rejection_reason TEXT CHECK (rejection_reason IS NULL OR rejection_reason IN
  ('no_response','position_filled','not_enough_experience','overqualified','skills_mismatch',
   'location_or_work_mode','compensation','timing_or_headcount','culture_or_fit','withdrew','other','unknown'));
ALTER TABLE applications ADD COLUMN rejection_note TEXT CHECK (rejection_note IS NULL OR length(rejection_note) <= 1000);
