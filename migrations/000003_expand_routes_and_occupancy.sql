-- 000003_expand_routes_and_occupancy.sql
-- Adds reverse train 18101, Delhi <-> Mumbai Rajdhani (12952/12951),
-- Delhi <-> Hyderabad Telangana Express (12724/12723), reverse 12423,
-- 2A Coach A1 berths, and realistic mid-journey berth occupancy.

-- 1. Additional Stations for Mumbai Rajdhani & Telangana Express
INSERT INTO stations (code, name, latitude, longitude) VALUES
('KOTA', 'Kota Junction', 25.2229, 75.8819),
('NAD', 'Nagda Junction', 23.4578, 75.4175),
('RTM', 'Ratlam Junction', 23.3315, 75.0367),
('BRC', 'Vadodara Junction', 22.3106, 73.1809),
('ST', 'Surat', 21.2049, 72.8411),
('BVI', 'Borivali', 19.2288, 72.8568),
('MMCT', 'Mumbai Central', 18.9690, 72.8193),
('MTJ', 'Mathura Junction', 27.4765, 77.6730),
('AGC', 'Agra Cantt', 27.1578, 77.9896),
('GWL', 'Gwalior Junction', 26.2124, 78.1772),
('VGLJ', 'Virangana Lakshmibai Jhansi Jn', 25.4484, 78.5685),
('BPL', 'Bhopal Junction', 23.2683, 77.4133),
('NGP', 'Nagpur Junction', 21.1520, 79.0887),
('BPQ', 'Balharshah Junction', 19.8456, 79.3547),
('KZJ', 'Kazipet Junction', 17.9737, 79.5112),
('SC', 'Secunderabad Junction', 17.4344, 78.5013),
('HYB', 'Hyderabad Deccan', 17.3921, 78.4673)
ON CONFLICT (code) DO NOTHING;

-- 2. Trains (Reverse 18101, Mumbai Rajdhani 12952/12951, Telangana Exp 12724/12723, Reverse 12423)
INSERT INTO trains (id, train_number, name, source_station_id, dest_station_id) VALUES
(4, '18101', 'Ranchi - Jammu Tawi Express', (SELECT id FROM stations WHERE code='RNC'), (SELECT id FROM stations WHERE code='JAT')),
(5, '12952', 'Mumbai Tejas Rajdhani Express', (SELECT id FROM stations WHERE code='NDLS'), (SELECT id FROM stations WHERE code='MMCT')),
(6, '12951', 'New Delhi Tejas Rajdhani Express', (SELECT id FROM stations WHERE code='MMCT'), (SELECT id FROM stations WHERE code='NDLS')),
(7, '12724', 'Telangana Express (NDLS - HYB)', (SELECT id FROM stations WHERE code='NDLS'), (SELECT id FROM stations WHERE code='HYB')),
(8, '12723', 'Telangana Express (HYB - NDLS)', (SELECT id FROM stations WHERE code='HYB'), (SELECT id FROM stations WHERE code='NDLS')),
(9, '12423', 'DDU - NDLS Rajdhani Express', (SELECT id FROM stations WHERE code='DDU'), (SELECT id FROM stations WHERE code='NDLS'))
ON CONFLICT (train_number) DO NOTHING;

-- 3. Schedule for Train 18101 (Ranchi -> Jammu Tawi: 16 stops)
INSERT INTO train_schedule_stations (train_id, station_id, station_idx, distance_km, arrival_time, departure_time, day_offset) VALUES
(4, (SELECT id FROM stations WHERE code='RNC'),  0, 0,    '17:05', '17:05', 0),
(4, (SELECT id FROM stations WHERE code='MURI'), 1, 65,   '18:15', '18:20', 0),
(4, (SELECT id FROM stations WHERE code='BKSC'), 2, 118,  '19:20', '19:25', 0),
(4, (SELECT id FROM stations WHERE code='GMO'),  3, 151,  '20:15', '20:25', 0),
(4, (SELECT id FROM stations WHERE code='KQR'),  4, 244,  '21:40', '21:42', 0),
(4, (SELECT id FROM stations WHERE code='GAYA'), 5, 321,  '23:05', '23:10', 0),
(4, (SELECT id FROM stations WHERE code='DDU'),  6, 526,  '02:10', '02:20', 1),
(4, (SELECT id FROM stations WHERE code='PRYJ'), 7, 679,  '04:55', '05:05', 1),
(4, (SELECT id FROM stations WHERE code='CNB'),  8, 873,  '07:50', '08:00', 1),
(4, (SELECT id FROM stations WHERE code='ALJN'), 9, 1183, '12:15', '12:17', 1),
(4, (SELECT id FROM stations WHERE code='DLI'),  10, 1309, '14:30', '14:55', 1),
(4, (SELECT id FROM stations WHERE code='UMB'),  11, 1508, '18:10', '18:20', 1),
(4, (SELECT id FROM stations WHERE code='LDH'),  12, 1622, '20:05', '20:15', 1),
(4, (SELECT id FROM stations WHERE code='JRC'),  13, 1674, '21:05', '21:10', 1),
(4, (SELECT id FROM stations WHERE code='PTKC'), 14, 1787, '23:00', '23:05', 1),
(4, (SELECT id FROM stations WHERE code='JAT'),  15, 1886, '01:15', '01:15', 2)
ON CONFLICT DO NOTHING;

-- 4. Schedule for Train 12952 (New Delhi -> Mumbai Central)
INSERT INTO train_schedule_stations (train_id, station_id, station_idx, distance_km, arrival_time, departure_time, day_offset) VALUES
(5, (SELECT id FROM stations WHERE code='NDLS'), 0, 0,    '16:55', '16:55', 0),
(5, (SELECT id FROM stations WHERE code='KOTA'), 1, 465,  '21:30', '21:40', 0),
(5, (SELECT id FROM stations WHERE code='NAD'),  2, 690,  '00:05', '00:07', 1),
(5, (SELECT id FROM stations WHERE code='RTM'),  3, 731,  '00:40', '00:43', 1),
(5, (SELECT id FROM stations WHERE code='BRC'),  4, 992,  '03:45', '03:55', 1),
(5, (SELECT id FROM stations WHERE code='ST'),   5, 1121, '05:15', '05:20', 1),
(5, (SELECT id FROM stations WHERE code='BVI'),  6, 1354, '07:53', '07:55', 1),
(5, (SELECT id FROM stations WHERE code='MMCT'), 7, 1384, '08:35', '08:35', 1)
ON CONFLICT DO NOTHING;

-- 5. Schedule for Train 12951 (Mumbai Central -> New Delhi)
INSERT INTO train_schedule_stations (train_id, station_id, station_idx, distance_km, arrival_time, departure_time, day_offset) VALUES
(6, (SELECT id FROM stations WHERE code='MMCT'), 0, 0,    '17:00', '17:00', 0),
(6, (SELECT id FROM stations WHERE code='BVI'),  1, 30,   '17:22', '17:24', 0),
(6, (SELECT id FROM stations WHERE code='ST'),   2, 263,  '19:43', '19:48', 0),
(6, (SELECT id FROM stations WHERE code='BRC'),  3, 392,  '21:06', '21:16', 0),
(6, (SELECT id FROM stations WHERE code='RTM'),  4, 653,  '00:25', '00:28', 1),
(6, (SELECT id FROM stations WHERE code='NAD'),  5, 694,  '01:08', '01:10', 1),
(6, (SELECT id FROM stations WHERE code='KOTA'), 6, 919,  '03:20', '03:30', 1),
(6, (SELECT id FROM stations WHERE code='NDLS'), 7, 1384, '08:32', '08:32', 1)
ON CONFLICT DO NOTHING;

-- 6. Schedule for Train 12724 (New Delhi -> Hyderabad)
INSERT INTO train_schedule_stations (train_id, station_id, station_idx, distance_km, arrival_time, departure_time, day_offset) VALUES
(7, (SELECT id FROM stations WHERE code='NDLS'), 0, 0,    '16:00', '16:00', 0),
(7, (SELECT id FROM stations WHERE code='MTJ'),  1, 141,  '17:26', '17:28', 0),
(7, (SELECT id FROM stations WHERE code='AGC'),  2, 195,  '18:05', '18:10', 0),
(7, (SELECT id FROM stations WHERE code='GWL'),  3, 313,  '19:28', '19:30', 0),
(7, (SELECT id FROM stations WHERE code='VGLJ'), 4, 410,  '20:42', '20:50', 0),
(7, (SELECT id FROM stations WHERE code='BPL'),  5, 701,  '00:25', '00:35', 1),
(7, (SELECT id FROM stations WHERE code='NGP'),  6, 1088, '06:00', '06:05', 1),
(7, (SELECT id FROM stations WHERE code='BPQ'),  7, 1299, '09:05', '09:10', 1),
(7, (SELECT id FROM stations WHERE code='KZJ'),  8, 1534, '12:25', '12:27', 1),
(7, (SELECT id FROM stations WHERE code='SC'),   9, 1667, '14:40', '14:45', 1),
(7, (SELECT id FROM stations WHERE code='HYB'),  10, 1677, '15:20', '15:20', 1)
ON CONFLICT DO NOTHING;

-- 7. Schedule for Train 12723 (Hyderabad -> New Delhi)
INSERT INTO train_schedule_stations (train_id, station_id, station_idx, distance_km, arrival_time, departure_time, day_offset) VALUES
(8, (SELECT id FROM stations WHERE code='HYB'),  0, 0,    '06:25', '06:25', 0),
(8, (SELECT id FROM stations WHERE code='SC'),   1, 10,   '06:45', '06:50', 0),
(8, (SELECT id FROM stations WHERE code='KZJ'),  2, 143,  '08:38', '08:40', 0),
(8, (SELECT id FROM stations WHERE code='BPQ'),  3, 378,  '11:55', '12:00', 0),
(8, (SELECT id FROM stations WHERE code='NGP'),  4, 589,  '15:00', '15:05', 0),
(8, (SELECT id FROM stations WHERE code='BPL'),  5, 985,  '20:30', '20:40', 0),
(8, (SELECT id FROM stations WHERE code='VGLJ'), 6, 1276, '00:15', '00:23', 1),
(8, (SELECT id FROM stations WHERE code='GWL'),  7, 1373, '01:30', '01:32', 1),
(8, (SELECT id FROM stations WHERE code='AGC'),  8, 1491, '03:00', '03:05', 1),
(8, (SELECT id FROM stations WHERE code='MTJ'),  9, 1545, '03:45', '03:47', 1),
(8, (SELECT id FROM stations WHERE code='NDLS'), 10, 1677, '06:00', '06:00', 1)
ON CONFLICT DO NOTHING;

-- 8. Schedule for Train 12423 (DDU -> NDLS reverse leg)
INSERT INTO train_schedule_stations (train_id, station_id, station_idx, distance_km, arrival_time, departure_time, day_offset) VALUES
(9, (SELECT id FROM stations WHERE code='DDU'),  0, 0,   '23:05', '23:15', 0),
(9, (SELECT id FROM stations WHERE code='CNB'),  1, 346, '03:10', '03:15', 1),
(9, (SELECT id FROM stations WHERE code='NDLS'), 2, 786, '08:35', '08:35', 1)
ON CONFLICT DO NOTHING;

-- 9. Seed Coaches for New Trains (so SplitRoute shows available seats)
INSERT INTO coaches (id, train_id, coach_number, coach_class, total_berths) VALUES
(6,  4, 'S1', 'SL', 72),
(7,  4, 'B1', '3A', 72),
(8,  5, 'B1', '3A', 72),
(9,  6, 'B1', '3A', 72),
(10, 7, 'S1', 'SL', 72),
(11, 8, 'S1', 'SL', 72),
(12, 9, 'B1', '3A', 72)
ON CONFLICT DO NOTHING;

-- 10. Seed Berths for Train 18102 Coach A1 (2A, coach_id = 5, 54 berths)
INSERT INTO berths (coach_id, berth_number, berth_type, cabin_number)
SELECT
    5 AS coach_id,
    s.b_num AS berth_number,
    CASE
        WHEN (s.b_num % 6) IN (1, 3) THEN 'LB'
        WHEN (s.b_num % 6) IN (2, 4) THEN 'UB'
        WHEN (s.b_num % 6) = 5 THEN 'SL'
        ELSE 'SU'
    END AS berth_type,
    ((s.b_num - 1) / 6) + 1 AS cabin_number
FROM generate_series(1, 54) AS s(b_num)
ON CONFLICT DO NOTHING;

-- Seed 24 sample berths for each new train coach so SplitRoute availability is realistic
INSERT INTO berths (coach_id, berth_number, berth_type, cabin_number)
SELECT
    c_id,
    s.b_num,
    CASE WHEN (s.b_num % 8) IN (1,4) THEN 'LB' WHEN (s.b_num % 8) IN (2,5) THEN 'MB' WHEN (s.b_num % 8) IN (3,6) THEN 'UB' WHEN (s.b_num % 8) = 7 THEN 'SL' ELSE 'SU' END,
    ((s.b_num - 1) / 8) + 1
FROM unnest(ARRAY[6, 7, 8, 9, 10, 11, 12]) AS c_id
CROSS JOIN generate_series(1, 24) AS s(b_num)
ON CONFLICT DO NOTHING;

-- 11. Realistic Mid-Journey Occupancy for Train 18102 3A (B1) & 2A (A1) on 2026-11-28
-- B1 (coach_id=3): Mark all berths occupied except 8 realistic vacant berths
INSERT INTO berth_allocations (berth_id, journey_date, occupancy_mask)
SELECT id, '2026-11-28', 32767
FROM berths
WHERE coach_id = 3 AND berth_number NOT IN (4, 11, 18, 25, 33, 44, 57, 68)
ON CONFLICT (berth_id, journey_date) DO UPDATE SET occupancy_mask = EXCLUDED.occupancy_mask;

-- Ensure those 8 berths in B1 are genuinely vacant
DELETE FROM berth_allocations
WHERE journey_date = '2026-11-28'
  AND berth_id IN (SELECT id FROM berths WHERE coach_id = 3 AND berth_number IN (4, 11, 18, 25, 33, 44, 57, 68));

-- A1 (coach_id=5): Mark all berths occupied except 6 realistic vacant berths
INSERT INTO berth_allocations (berth_id, journey_date, occupancy_mask)
SELECT id, '2026-11-28', 32767
FROM berths
WHERE coach_id = 5 AND berth_number NOT IN (2, 9, 17, 28, 39, 48)
ON CONFLICT (berth_id, journey_date) DO UPDATE SET occupancy_mask = EXCLUDED.occupancy_mask;

DELETE FROM berth_allocations
WHERE journey_date = '2026-11-28'
  AND berth_id IN (SELECT id FROM berths WHERE coach_id = 5 AND berth_number IN (2, 9, 17, 28, 39, 48));

-- Reset Priya Singh's demo PNR back to S1 Berth 2 (SL) so she can test upgrading cleanly
UPDATE pnr_sessions
SET coach_id = 1, berth_id = 2, current_status = 'CONFIRMED'
WHERE pnr_number = '8291038472';
