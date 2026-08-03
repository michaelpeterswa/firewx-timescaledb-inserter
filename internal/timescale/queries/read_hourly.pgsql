-- Hourly-bucketed weather for one station over [from, to).
-- Each bucket takes the last reading of the hour: the value nearest the top of
-- the next hour, and rain_last_60_min there is the trailing hour's rainfall.
SELECT
    time_bucket('1 hour', time) AS bucket,
    last(temperature, time) AS temperature,
    last(humidity, time) AS humidity,
    last(wind_speed_avg_last_10_min, time) AS wind_speed,
    last(solar_radiation, time) AS solar_radiation,
    last(rain_last_60_min, time) AS rain
FROM
    sensors.vantagepro2plus
WHERE
    device_id = $1
    AND time >= $2
    AND time < $3
GROUP BY
    bucket
HAVING
    last(temperature, time) IS NOT NULL
    AND last(humidity, time) IS NOT NULL
    AND last(solar_radiation, time) IS NOT NULL
ORDER BY
    bucket;
