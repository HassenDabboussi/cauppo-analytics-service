ALTER TABLE analytics_menu_items
    ADD COLUMN IF NOT EXISTS extra_ids JSONB;

UPDATE analytics_menu_items
SET extra_ids = '[]'::jsonb
WHERE extra_ids IS NULL
   OR extra_ids = 'null'::jsonb;

ALTER TABLE analytics_menu_items
    ALTER COLUMN extra_ids SET DEFAULT '[]'::jsonb,
    ALTER COLUMN extra_ids SET NOT NULL;
