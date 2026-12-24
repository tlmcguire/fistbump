-- Item 127: the employer's application portal and the closing date, per application.
ALTER TABLE applications ADD COLUMN portal_url TEXT;
ALTER TABLE applications ADD COLUMN deadline TEXT;
