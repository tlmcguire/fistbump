-- Item 112: a decision deadline on an offer (an application in the Offered stage).
ALTER TABLE applications ADD COLUMN offer_deadline TEXT;
