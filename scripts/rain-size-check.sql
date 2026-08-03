-- rain-size-check.sql
--
-- Decides FIREWX_RAIN_SIZE before a backfill. The Davis WeatherLink Live local
-- API reports rain as tipping-bucket COUNTS, and you multiply by the collector
-- size to get depth. But some ingesters store depth directly. This tells which,
-- so the inserter reads precipitation correctly.
--
-- Run it against your live database (psql, pgAdmin, or a Grafana panel). It does
-- not run in CI: the throwaway TimescaleDB has no rain in it.
--
-- Reading query 1 (one row):
--
--   COUNTS  -> hour_values_are_integers = true, smallest_nonzero_hour = 1, and
--              year_to_date_rain is ~100x your real annual rainfall.
--              Set FIREWX_RAIN_SIZE from the collector enum:
--                  rain_size 1 = 0.01 in   -> FIREWX_RAIN_SIZE=0.01
--                  rain_size 2 = 0.2 mm    -> FIREWX_RAIN_SIZE=0.007874
--                  rain_size 3 = 0.1 mm    -> FIREWX_RAIN_SIZE=0.003937
--                  rain_size 4 = 0.001 in  -> FIREWX_RAIN_SIZE=0.001
--
--   DEPTH   -> hour_values_are_integers = false, smallest_nonzero_hour ~ 0.01,
--              and year_to_date_rain ~ your real annual rainfall.
--              The ingester already converted; set FIREWX_RAIN_SIZE=1.
--
-- The two signals (integer-vs-fractional and the year_to_date magnitude) should
-- agree. If they do not, query 2 shows the raw values.

-- 1. The summary.
SELECT
    mode() WITHIN GROUP (ORDER BY rain_size)                     AS rain_size_enum,
    count(*) FILTER (WHERE rain_last_60_min > 0)                 AS wet_rows,
    min(rain_last_60_min) FILTER (WHERE rain_last_60_min > 0)    AS smallest_nonzero_hour,
    bool_and(rain_last_60_min = floor(rain_last_60_min))
        FILTER (WHERE rain_last_60_min > 0)                      AS hour_values_are_integers,
    max(rainfall_year)                                          AS year_to_date_rain
FROM sensors.vantagepro2plus;

-- 2. A peek at real wet rows, to eyeball the units.
SELECT time, rain_size, rain_rate_last, rain_last_60_min, rain_last_24_hour, rainfall_year
FROM sensors.vantagepro2plus
WHERE rain_last_60_min > 0
ORDER BY time DESC
LIMIT 15;
