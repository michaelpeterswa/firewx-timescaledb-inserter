SELECT
    state
FROM
    sensors.nfdrs_state
WHERE
    device_id = $1
    AND fuel_model = $2;
