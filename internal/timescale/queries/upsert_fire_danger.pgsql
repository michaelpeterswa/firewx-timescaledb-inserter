INSERT INTO
    sensors.fire_danger (
        time, device_id, fuel_model,
        dead_fuel_moisture_1hr, dead_fuel_moisture_10hr,
        dead_fuel_moisture_100hr, dead_fuel_moisture_1000hr,
        live_fuel_moisture_herbaceous, live_fuel_moisture_woody,
        fuel_temperature, kbdi, gsi,
        spread_component, energy_release_component,
        burning_index, ignition_component, spinup
    )
VALUES
    ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17)
ON CONFLICT (device_id, time) DO UPDATE SET
    fuel_model = EXCLUDED.fuel_model,
    dead_fuel_moisture_1hr = EXCLUDED.dead_fuel_moisture_1hr,
    dead_fuel_moisture_10hr = EXCLUDED.dead_fuel_moisture_10hr,
    dead_fuel_moisture_100hr = EXCLUDED.dead_fuel_moisture_100hr,
    dead_fuel_moisture_1000hr = EXCLUDED.dead_fuel_moisture_1000hr,
    live_fuel_moisture_herbaceous = EXCLUDED.live_fuel_moisture_herbaceous,
    live_fuel_moisture_woody = EXCLUDED.live_fuel_moisture_woody,
    fuel_temperature = EXCLUDED.fuel_temperature,
    kbdi = EXCLUDED.kbdi,
    gsi = EXCLUDED.gsi,
    spread_component = EXCLUDED.spread_component,
    energy_release_component = EXCLUDED.energy_release_component,
    burning_index = EXCLUDED.burning_index,
    ignition_component = EXCLUDED.ignition_component,
    spinup = EXCLUDED.spinup;
