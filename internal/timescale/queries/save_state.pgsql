INSERT INTO
    sensors.nfdrs_state (device_id, fuel_model, updated_at, state_schema_version, state)
VALUES
    ($1, $2, $3, $4, $5)
ON CONFLICT (device_id, fuel_model) DO UPDATE SET
    updated_at = EXCLUDED.updated_at,
    state_schema_version = EXCLUDED.state_schema_version,
    state = EXCLUDED.state;
