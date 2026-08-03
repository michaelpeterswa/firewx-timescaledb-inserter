SELECT
    time
FROM
    sensors.fire_danger
WHERE
    device_id = $1
    AND fuel_model = $2
ORDER BY
    time DESC
LIMIT
    1;
