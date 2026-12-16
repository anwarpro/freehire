-- Facebook scraping is retired; Museboard delivers posts through external intake.
ALTER TABLE facebook_group_sources ALTER COLUMN collection_method SET DEFAULT 'external';
UPDATE facebook_group_sources SET collection_method='external',version=version+1
WHERE collection_method='apify';
