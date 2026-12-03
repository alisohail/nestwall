ALTER TABLE task_definitions ADD COLUMN expiry_mode TEXT
    CHECK (expiry_mode IS NULL OR expiry_mode IN ('family', 'duration', 'end_of_day'));

ALTER TABLE task_templates ADD COLUMN expiry_mode TEXT
    CHECK (expiry_mode IS NULL OR expiry_mode IN ('family', 'duration', 'end_of_day'));
