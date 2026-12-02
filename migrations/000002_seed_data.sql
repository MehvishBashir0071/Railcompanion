-- 000002_seed_data.sql

-- 1. Insert Stations
INSERT INTO stations (code, name, latitude, longitude) VALUES
('JAT', 'Jammu Tawi', 32.7058, 74.8804),
('PTKC', 'Pathankot Cantt', 32.2570, 75.6425),
('JRC', 'Jalandhar Cantt', 31.2956, 75.6179),
('LDH', 'Ludhiana Junction', 30.9010, 75.8573),
('UMB', 'Ambala Cantt', 30.3478, 76.8407),
('DLI', 'Old Delhi Junction', 28.6619, 77.2309),
('NDLS', 'New Delhi', 28.6415, 77.2195),
('ALJN', 'Aligarh Junction', 27.8974, 78.0880),
('CNB', 'Kanpur Central', 26.4547, 80.3507),
('PRYJ', 'Prayagraj Junction', 25.4358, 81.8463),
('DDU', 'Pt. Deen Dayal Upadhyaya Jn', 25.2818, 83.1197),
('GAYA', 'Gaya Junction', 24.7955, 84.9994),
('KQR', 'Koderma Junction', 24.4674, 85.5939),
('GMO', 'NSCB Jn Gomoh', 23.8741, 86.1558),
('BKSC', 'Bokaro Steel City', 23.6346, 86.1582),
('MURI', 'Muri Junction', 23.3768, 85.8617),
('RNC', 'Ranchi Junction', 23.3441, 85.3096),
('LKO', 'Lucknow Charbagh', 26.8322, 80.9197),
('PNBE', 'Patna Junction', 25.6022, 85.1376)
ON CONFLICT (code) DO NOTHING;

-- 2. Insert Trains
-- 18102: Jammu Tawi to Ranchi (Tata Muri Link Express)
INSERT INTO trains (id, train_number, name, source_station_id, dest_station_id)
VALUES (1, '18102', 'Jammu Tawi - Ranchi Express', 
    (SELECT id FROM stations WHERE code='JAT'), 
    (SELECT id FROM stations WHERE code='RNC'))
ON CONFLICT (train_number) DO NOTHING;

-- 12424: New Delhi to Pt Deen Dayal / Patna (Rajdhani)
INSERT INTO trains (id, train_number, name, source_station_id, dest_station_id)
VALUES (2, '12424', 'NDLS - DBRG Rajdhani Express',
    (SELECT id FROM stations WHERE code='NDLS'),
    (SELECT id FROM stations WHERE code='DDU'))
ON CONFLICT (train_number) DO NOTHING;

-- 13352: Dhanbad / Bokaro to Ranchi Express
INSERT INTO trains (id, train_number, name, source_station_id, dest_station_id)
VALUES (3, '13352', 'Dhanbad - Alappuzha Express (via Ranchi)',
    (SELECT id FROM stations WHERE code='BKSC'),
    (SELECT id FROM stations WHERE code='RNC'))
ON CONFLICT (train_number) DO NOTHING;

-- 3. Schedule for Train 18102 (Jammu -> Ranchi: 16 station stops, mapped to bit indexes 0..15)
INSERT INTO train_schedule_stations (train_id, station_id, station_idx, distance_km, arrival_time, departure_time, day_offset)
VALUES
(1, (SELECT id FROM stations WHERE code='JAT'),  0, 0,    '14:20', '14:20', 0),
(1, (SELECT id FROM stations WHERE code='PTKC'), 1, 99,   '16:00', '16:05', 0),
(1, (SELECT id FROM stations WHERE code='JRC'),  2, 212,  '17:55', '18:00', 0),
(1, (SELECT id FROM stations WHERE code='LDH'),  3, 264,  '18:50', '19:00', 0),
(1, (SELECT id FROM stations WHERE code='UMB'),  4, 378,  '20:45', '20:55', 0),
(1, (SELECT id FROM stations WHERE code='DLI'),  5, 577,  '23:45', '00:15', 0),
(1, (SELECT id FROM stations WHERE code='ALJN'), 6, 703,  '02:13', '02:15', 1),
(1, (SELECT id FROM stations WHERE code='CNB'),  7, 1013, '06:55', '07:05', 1),
(1, (SELECT id FROM stations WHERE code='PRYJ'), 8, 1207, '09:40', '09:45', 1),
(1, (SELECT id FROM stations WHERE code='DDU'),  9, 1360, '12:40', '12:50', 1),
(1, (SELECT id FROM stations WHERE code='GAYA'), 10, 1565, '15:40', '15:45', 1),
(1, (SELECT id FROM stations WHERE code='KQR'),  11, 1642, '17:02', '17:04', 1),
(1, (SELECT id FROM stations WHERE code='GMO'),  12, 1735, '18:35', '18:45', 1),
(1, (SELECT id FROM stations WHERE code='BKSC'), 13, 1768, '19:40', '19:45', 1),
(1, (SELECT id FROM stations WHERE code='MURI'), 14, 1821, '20:45', '20:50', 1),
(1, (SELECT id FROM stations WHERE code='RNC'),  15, 1886, '22:15', '22:15', 1)
ON CONFLICT DO NOTHING;

-- Alternate Leg 1: Train 12424 (NDLS -> DDU)
INSERT INTO train_schedule_stations (train_id, station_id, station_idx, distance_km, arrival_time, departure_time, day_offset)
VALUES
(2, (SELECT id FROM stations WHERE code='NDLS'), 0, 0,   '16:10', '16:10', 0),
(2, (SELECT id FROM stations WHERE code='CNB'),  1, 440, '21:30', '21:35', 0),
(2, (SELECT id FROM stations WHERE code='DDU'),  2, 786, '01:25', '01:35', 1)
ON CONFLICT DO NOTHING;

-- Alternate Leg 2: Train 13352 (BKSC -> RNC)
INSERT INTO train_schedule_stations (train_id, station_id, station_idx, distance_km, arrival_time, departure_time, day_offset)
VALUES
(3, (SELECT id FROM stations WHERE code='BKSC'), 0, 0,   '11:45', '11:50', 0),
(3, (SELECT id FROM stations WHERE code='MURI'), 1, 53,  '12:50', '12:55', 0),
(3, (SELECT id FROM stations WHERE code='RNC'),  2, 118, '14:05', '14:20', 0)
ON CONFLICT DO NOTHING;

-- 4. Coaches for Train 18102
INSERT INTO coaches (id, train_id, coach_number, coach_class, total_berths) VALUES
(1, 1, 'S1', 'SL', 72),
(2, 1, 'S2', 'SL', 72),
(3, 1, 'B1', '3A', 72),
(4, 1, 'B2', '3A', 72),
(5, 1, 'A1', '2A', 54)
ON CONFLICT DO NOTHING;

-- 5. Berths for Sleeper Coach S1 (72 berths)
INSERT INTO berths (coach_id, berth_number, berth_type, cabin_number)
SELECT 
    1 AS coach_id,
    s.b_num AS berth_number,
    CASE 
        WHEN (s.b_num % 8) IN (1, 4) THEN 'LB'
        WHEN (s.b_num % 8) IN (2, 5) THEN 'MB'
        WHEN (s.b_num % 8) IN (3, 6) THEN 'UB'
        WHEN (s.b_num % 8) = 7 THEN 'SL'
        WHEN (s.b_num % 8) = 0 THEN 'SU'
    END AS berth_type,
    ((s.b_num - 1) / 8) + 1 AS cabin_number
FROM generate_series(1, 72) AS s(b_num)
ON CONFLICT DO NOTHING;

-- 5. Berths for 3A Coach B1 (72 berths)
INSERT INTO berths (coach_id, berth_number, berth_type, cabin_number)
SELECT 
    3 AS coach_id,
    s.b_num AS berth_number,
    CASE 
        WHEN (s.b_num % 8) IN (1, 4) THEN 'LB'
        WHEN (s.b_num % 8) IN (2, 5) THEN 'MB'
        WHEN (s.b_num % 8) IN (3, 6) THEN 'UB'
        WHEN (s.b_num % 8) = 7 THEN 'SL'
        WHEN (s.b_num % 8) = 0 THEN 'SU'
    END AS berth_type,
    ((s.b_num - 1) / 8) + 1 AS cabin_number
FROM generate_series(1, 72) AS s(b_num)
ON CONFLICT DO NOTHING;

-- 6. Initial Sample Bookings & PNR Sessions (for instant demo testing)
-- Date: 2026-11-28
-- Passenger 1: Senior Citizen in Coach S1 Berth 3 (UB - Upper Berth), desperately wants Lower Berth (LB)
INSERT INTO pnr_sessions (pnr_number, train_id, from_station_id, to_station_id, journey_date, passenger_name, passenger_age, passenger_gender, coach_id, berth_id, current_status)
VALUES
('2819482014', 1, (SELECT id FROM stations WHERE code='JAT'), (SELECT id FROM stations WHERE code='RNC'), '2026-11-28', 'Ramesh Sharma', 68, 'M', 1, 3, 'CONFIRMED'),
('4910284719', 1, (SELECT id FROM stations WHERE code='LDH'), (SELECT id FROM stations WHERE code='CNB'), '2026-11-28', 'Ankit Verma', 24, 'M', 1, 1, 'CONFIRMED'),
('8291038472', 1, (SELECT id FROM stations WHERE code='DLI'), (SELECT id FROM stations WHERE code='GAYA'), '2026-11-28', 'Priya Singh', 27, 'F', 1, 2, 'CONFIRMED')
ON CONFLICT (pnr_number) DO NOTHING;

-- 7. Seed Initial Allocation Bitmasks for Coach S1 on 2026-11-28
-- Ramesh Sharma on Berth 3 (UB): Occupied from JAT(0) to RNC(15) -> 16 stations -> mask = (1<<15)-1 = 0x7FFF
INSERT INTO berth_allocations (berth_id, journey_date, occupancy_mask)
VALUES 
(3, '2026-11-28', 32767), -- 0x7FFF (fully occupied JAT to RNC)
(1, '2026-11-28', 120),   -- LDH(3) to CNB(7) -> bits 3,4,5,6 set = 8+16+32+64 = 120
(2, '2026-11-28', 992)    -- DLI(5) to GAYA(10) -> bits 5,6,7,8,9 set = 32+64+128+256+512 = 992
ON CONFLICT (berth_id, journey_date) DO UPDATE SET occupancy_mask = EXCLUDED.occupancy_mask;
