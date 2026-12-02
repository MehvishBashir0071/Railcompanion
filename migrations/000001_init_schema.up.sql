-- 000001_init_schema.up.sql

CREATE TABLE IF NOT EXISTS stations (
    id SERIAL PRIMARY KEY,
    code VARCHAR(10) UNIQUE NOT NULL,
    name VARCHAR(100) NOT NULL,
    latitude DOUBLE PRECISION,
    longitude DOUBLE PRECISION
);

CREATE TABLE IF NOT EXISTS trains (
    id SERIAL PRIMARY KEY,
    train_number VARCHAR(10) UNIQUE NOT NULL,
    name VARCHAR(100) NOT NULL,
    source_station_id INT REFERENCES stations(id),
    dest_station_id INT REFERENCES stations(id)
);

CREATE TABLE IF NOT EXISTS train_schedule_stations (
    id SERIAL PRIMARY KEY,
    train_id INT REFERENCES trains(id) ON DELETE CASCADE,
    station_id INT REFERENCES stations(id),
    station_idx INT NOT NULL, -- 0 to 63 mapped directly to 64-bit uint64 mask
    distance_km INT NOT NULL DEFAULT 0,
    arrival_time VARCHAR(10),
    departure_time VARCHAR(10),
    day_offset INT DEFAULT 0,
    CONSTRAINT uq_train_station_idx UNIQUE (train_id, station_idx),
    CONSTRAINT uq_train_station UNIQUE (train_id, station_id)
);

CREATE TABLE IF NOT EXISTS coaches (
    id SERIAL PRIMARY KEY,
    train_id INT REFERENCES trains(id) ON DELETE CASCADE,
    coach_number VARCHAR(10) NOT NULL,
    coach_class VARCHAR(10) NOT NULL, -- 'SL', '3A', '2A', '1A'
    total_berths INT NOT NULL,
    CONSTRAINT uq_train_coach UNIQUE (train_id, coach_number)
);

CREATE TABLE IF NOT EXISTS berths (
    id SERIAL PRIMARY KEY,
    coach_id INT REFERENCES coaches(id) ON DELETE CASCADE,
    berth_number INT NOT NULL,
    berth_type VARCHAR(10) NOT NULL, -- 'LB', 'MB', 'UB', 'SL', 'SU', 'CP'
    cabin_number INT NOT NULL,
    CONSTRAINT uq_coach_berth UNIQUE (coach_id, berth_number)
);

CREATE TABLE IF NOT EXISTS berth_allocations (
    id SERIAL PRIMARY KEY,
    berth_id INT REFERENCES berths(id) ON DELETE CASCADE,
    journey_date DATE NOT NULL,
    occupancy_mask BIGINT NOT NULL DEFAULT 0,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uq_berth_date UNIQUE (berth_id, journey_date)
);

CREATE TABLE IF NOT EXISTS pnr_sessions (
    id SERIAL PRIMARY KEY,
    pnr_number VARCHAR(10) UNIQUE NOT NULL,
    train_id INT REFERENCES trains(id),
    from_station_id INT REFERENCES stations(id),
    to_station_id INT REFERENCES stations(id),
    journey_date DATE NOT NULL,
    passenger_name VARCHAR(100) NOT NULL,
    passenger_age INT NOT NULL,
    passenger_gender VARCHAR(10) NOT NULL,
    coach_id INT REFERENCES coaches(id),
    berth_id INT REFERENCES berths(id),
    current_status VARCHAR(20) DEFAULT 'CONFIRMED',
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS swap_requests (
    id SERIAL PRIMARY KEY,
    requester_pnr VARCHAR(10) REFERENCES pnr_sessions(pnr_number) ON DELETE CASCADE,
    coach_class VARCHAR(10) NOT NULL,
    current_berth_id INT REFERENCES berths(id),
    current_berth_type VARCHAR(10) NOT NULL,
    preferred_berth_type VARCHAR(10) NOT NULL,
    reason VARCHAR(50) NOT NULL,
    status VARCHAR(20) DEFAULT 'PENDING',
    matched_swap_id INT REFERENCES swap_requests(id),
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    expires_at TIMESTAMP WITH TIME ZONE NOT NULL
);

CREATE TABLE IF NOT EXISTS service_tickets (
    id SERIAL PRIMARY KEY,
    ticket_number VARCHAR(30) UNIQUE NOT NULL,
    pnr_number VARCHAR(10) REFERENCES pnr_sessions(pnr_number),
    train_id INT REFERENCES trains(id),
    coach_number VARCHAR(10) NOT NULL,
    berth_number INT NOT NULL,
    category VARCHAR(30) NOT NULL,
    priority VARCHAR(10) NOT NULL,
    description TEXT NOT NULL,
    status VARCHAR(20) DEFAULT 'OPEN',
    assigned_staff_id VARCHAR(50),
    assigned_staff_role VARCHAR(30),
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    escalated_to_head_tte BOOLEAN DEFAULT FALSE,
    resolved_at TIMESTAMP WITH TIME ZONE
);

CREATE INDEX IF NOT EXISTS idx_allocations_lookup ON berth_allocations (berth_id, journey_date);
CREATE INDEX IF NOT EXISTS idx_pnr_lookup ON pnr_sessions (pnr_number);
CREATE INDEX IF NOT EXISTS idx_swap_status ON swap_requests (status, coach_class);
CREATE INDEX IF NOT EXISTS idx_tickets_status ON service_tickets (status, priority);
