# 🚆 RailCompanion

**RailCompanion** is a production-styled, full-stack railway passenger & operations platform built in **Go**, **PostgreSQL 16**, **Redis 7**, and **Vanilla JS/CSS**, deployed live on Render (`https://railcompanion-1.onrender.com`).

It solves four real-world Indian Railways travel & operations problems through **3 role-based portals** (**Passenger**, **Coach Assistant**, and **Coach-wise TTE / Head TTE**):

1. **Find Your Route (`SplitRoute`)** — 2-Hop BFS graph pathfinding with layover constraints and sub-nanosecond **64-bit `uint64` bitmask** seat availability checks.
2. **Berth Swap (`BerthSwap`)** — Peer-to-peer berth exchange featuring **2-way bilateral** and **3-way circular cycle DFS** matching, **Redis `SETNX` 5-minute hold leases**, shared 6-digit handshake OTPs, and **deadlock-free PostgreSQL row-level locking** (`SELECT ... FOR UPDATE` with deterministic ID sorting).
3. **Coach Assistance (`CoachAssist`)** — 3-role service desk with **coach-partitioned Redis Sorted Sets** (`tickets:coach:<coach>`), zero-delay staff auto-assignment, **4-stage Finite State Machine (FSM)** (`ASSIGNED → OPEN → IN_PROGRESS → RESOLVED`), a **30s background SLA Watchdog Goroutine**, and **coach-wise TTE urgent warnings & reassignment**.
4. **Upgrade Your Seat (`VacantRadar`)** — Mid-journey vacant AC berth scanner using 64-bit bitmasks, official **Indian Railways telescopic tariff difference calculation**, and atomic 1-click upgrades issuing a **Digital Excess Fare Ticket (EFT)** receipt.

---

## 1. Back-of-the-Envelope Estimation

**Inputs:** ~10,000 active trains/day | ~1,000 passengers/train (10M DAU) | ~20–30 stops/train | ~5 actions/passenger/journey (route search, swap, ticket, upgrade).

| Metric | Calculation | Result |
| :--- | :--- | :--- |
| **Total Requests / Day** | `10M × 5` | **50 Million / day** |
| **Avg QPS** | `50M ÷ 100,000 sec` | **~500 QPS** |
| **Peak QPS (5×)** | `500 × 5` | **~2,500 QPS** |
| **Write QPS (Swaps, Tickets, Upgrades)** | `~20% of Peak` | **~500 writes/sec** |
| **Active Berth Allocation Rows** | `10,000 trains × 1,000 berths` | **~10M rows (~2 GB)** |

### What the Math Proves (Tech Stack Decisions)
- **~500 writes/sec + ~2 GB structured relational data** → Fits comfortably inside **PostgreSQL 16** (1K–5K writes/sec) while giving us **ACID transactions, B-Tree indexes, foreign keys, and `SELECT ... FOR UPDATE` row locks** (which NoSQL/Cassandra cannot provide without heavy workarounds).
- **Sub-nanosecond segment occupancy checks** → Instead of storing 30 rows per berth per stop (`300M` rows), we pack all stops of a train into a **single 64-bit `uint64` bitmask** (`~0.5 ns/op` bitwise `&`).
- **5-minute swap hold leases & priority queues (< 1ms)** → Offloaded to **Redis 7** (`SETNX` with TTL and `ZSET` Sorted Sets) so concurrent berth claims and coach priority sorting never hammer PostgreSQL.
- **High-concurrency I/O + 30s SLA background worker** → Built in **Go** for lightweight goroutines, clean `net/http` routing, and single-binary Docker deployment.

---

## 2. High-Level Architecture

```mermaid
flowchart TB
    Client["📱 Browser SPA<br/>(Passenger • Coach Assistant • TTE / Head TTE)"]
    LB["⚖️ Render Edge / Load Balancer<br/>(TLS Termination • Health Checks)"]
    Server["🚀 Go App Server (cmd/server)<br/>(net/http Mux • CORS • Request Validation)"]

    subgraph Services["Core Domain Services"]
        SR["🧭 SplitRoute<br/>(2-Hop BFS + Bitmask)"]
        BS["🔄 BerthSwap<br/>(2/3-Way DFS + OTP)"]
        CA["🛎️ CoachAssist<br/>(FSM + TTE Warnings)"]
        VR["⚡ VacantRadar<br/>(AC Bitmask + EFT)"]
    end

    SLA["⏱️ SLA Watchdog Goroutine<br/>(Ticks every 30s • >5m Breach)"]
    Redis[("⚡ Redis 7<br/>• SETNX 5m Hold Leases<br/>• 6-Digit OTP TTL<br/>• Coach ZSET Queues<br/>• TTE Urgent Warnings")]
    PG[("🐘 PostgreSQL 16<br/>• B-Tree Indexes<br/>• ACID Transactions<br/>• SELECT FOR UPDATE<br/>• uint64 Berth Bitmasks")]

    Client -->|"HTTPS / REST"| LB
    LB -->|"HTTP"| Server
    Server --> SR & BS & CA & VR
    SR --> PG
    BS --> Redis & PG
    CA --> Redis & PG
    VR --> PG
    SLA -->|"Scan Overdue (>5m)"| PG
    SLA -->|"Enqueue Escalation"| Redis
```

### APIs & HTTP Status Codes
- **SplitRoute:** `GET /api/routes/split?from=JAT&to=RNC&date=2026-11-28` → `200 OK`
- **BerthSwap:** `POST /api/swaps/request` → `201 Created` | `POST /api/swaps/confirm` → `200 OK` / `400 Invalid OTP` / `409 Hold Expired`
- **CoachAssist & TTE:** `POST /api/assist/tickets` → `201 Created` | `GET /api/assist/coach?coach=S1` → `200 OK` | `GET /api/assist/escalated?train_id=1&coaches=S1,S2` → `200 OK` | `POST /api/assist/transition` | `POST /api/assist/warn` | `POST /api/assist/reassign` → `200 OK`
- **VacantRadar:** `GET /api/radar/vacancies?pnr=8291038472&class=3A` → `200 OK` | `POST /api/radar/upgrade` → `200 OK`

### End-to-End Request Workflows (Service-by-Service)

#### ⚡ Shared Engine for Service 1 & Service 4: 64-Bit Bitmask (`uint64`)
Instead of running slow SQL `JOIN` queries across every intermediate station stop, each berth's occupancy across up to **64 stations** is packed into **one `uint64` integer (8 bytes)**:
- **Memory & Speed:**
  - `1` seat = `8 bytes` → `72` berths (1 coach) = `72` CPU `AND` operations (**~0.5 ns/op**).
  - `1,400` seats (1 full train) ≈ **11.2 KB**; `5,000` trains ≈ **56 MB** (easily fits in RAM).
- **How It Works (Simple Example):**
  - **Seat Occupancy Mask (`seatMask`):** Bit `i = 1` if occupied between station `i → i+1`, `0` if free.  
    Example: Seat booked for hops `0→1` and `1→2` → `000011` (`3`).
  - **Request Mask (`reqMask`):** `SegmentMask(fromIdx, toIdx)` sets bits `fromIdx..toIdx-1` to `1`.  
    Example: Passenger wants hops `2→4` → `001100` (`12`).
  - **Availability Check (`AND`):** `(seatMask & reqMask) == 0` → `000011 & 001100 = 0` → **Available!** (If `!= 0`, there is an overlap → **Occupied**).

#### Service 1: SplitRoute (Direct + 2-Hop BFS + Bitmask)
1. **Direct Route Check:** `GET /api/routes/split?from=DDU&to=RNC&date=2026-11-28` first checks if any single train connects `from → to` (`fromIdx < toIdx`), then counts free berths using `(seatMask & reqMask) == 0`.
2. **2-Hop BFS Intermediate Junction:** Builds an in-memory adjacency list (`adjMap[fromStationID]`) of all train segments, explores **Hop 1** (`origin → junction`) and **Hop 2** (`junction → destination`), and keeps valid transfers with a **60 to 360 minute (1–6 hr) layover** (e.g., `DDU → CNB` on `12423`, then `CNB → RNC` on `18102`).
3. **Bitmask Seat Count & Rank:** Runs the `uint64` bitmask check independently on **Leg 1** and **Leg 2**, then sorts fully `AVAILABLE` itineraries to the top by fastest total duration.

#### Service 4: VacantRadar (Mid-Journey AC Upgrade + Bitmask Flip + EFT)
1. **Scan Vacancies:** `GET /api/radar/vacancies?pnr=8291038472&class=3A` computes `reqMask` for the passenger's remaining stretch (`fromIdx → toIdx`), scans target AC berths (`3A`/`2A`) with `(seatMask & reqMask) == 0`, and calculates the **IRCTC telescopic fare difference** (min ₹50).
2. **Atomic Lock & Bitmask Flip:** `POST /api/radar/upgrade` opens a PostgreSQL transaction, locks `pnr_sessions` and `berth_allocations` (`FOR UPDATE`), re-verifies `(seatMask & reqMask) == 0`, then:
   - **New AC Berth:** `Occupy` (`seatMask | reqMask`) flips remaining hops to `1`.
   - **Old Berth:** `Release` (`seatMask & ^reqMask`) flips remaining hops back to `0` so another passenger can use it.
3. **Digital EFT Receipt:** Updates `pnr_sessions` (`UPGRADED`), commits, and returns an official **Digital EFT Receipt** (`EFT-UPG-...`) scoped to that passenger's PNR.

#### Service 2: BerthSwap (2/3-Way DFS + Redis `SETNX` + OTP + Atomic Swap)
1. **Submit Request:** Passenger submits `POST /api/swaps/request` → saved in PostgreSQL as `PENDING` (`201 Created`).
2. **Graph Match:** Service runs **2-way SQL match** or **3-way circular DFS** over pending requests.
3. **Hold Lease + OTP:** On match, Redis acquires **`SETNX` 5-minute hold leases** on the berths and stores a **6-digit OTP** (`TTL 5m`).
4. **Confirm & Commit:** Passenger submits `POST /api/swaps/confirm` with OTP → Server verifies OTP in Redis → opens PostgreSQL transaction, locks rows in **deterministic ascending ID order** (`SELECT ... FOR UPDATE`), swaps `pnr_sessions` berths, marks requests `COMPLETED`, and deletes Redis holds (`200 OK`).

#### Service 3: CoachAssist + SLA Watchdog + TTE Supervision
1. **Raise & Auto-Assign:** Passenger triggers `POST /api/assist/tickets` → Server maps coach/category to staff (e.g. `ATT_S1_01` or `RPF_ESCORT_CMD`), writes to PostgreSQL (`ASSIGNED`), and pushes into Redis Sorted Set `tickets:coach:S1` scored `10`–`100`.
2. **4-Stage FSM:** Coach Assistant opens (`OPEN`), starts (`IN_PROGRESS`), and resolves (`RESOLVED`) via `POST /api/assist/transition`, removing the ticket from Redis on completion.
3. **SLA Breach (>5m):** Background **Watchdog Goroutine** ticks every `30s`, flags overdue `ASSIGNED`/`OPEN` tickets (`escalated_to_head_tte = TRUE`), and routes them to `tickets:escalated:train:1`.
4. **TTE Supervision:** Coach TTE views `GET /api/assist/escalated?coaches=S1,S2` and sends **⚠️ Warn Assistant** (`POST /api/assist/warn`, bumping coach priority `+50` and showing a red alert banner on the assistant's card) or **🔄 Reassign** (`POST /api/assist/reassign`).

---

## 3. Component Responsibilities (Quick Revision)

- 📱 **Browser SPA (`web/`):** 3-role login (Passenger, Coach Assistant, TTE / Head TTE), live dashboards, OTP swap confirmation, and TTE warning banners.
- ⚖️ **Load Balancer (Render Edge):** Terminates TLS/HTTPS, forwards requests, and runs `/api/health` checks.
- 🚀 **Go HTTP Server (`cmd/server`):** `net/http` mux routing, CORS middleware, JSON parsing/validation, and graceful shutdown.
- 🧩 **4 Domain Services (`internal/services/`):** Encapsulate 2-Hop BFS, 2/3-Way DFS + OTP, 4-stage FSM + TTE warnings, and bitmask fare upgrades.
- ⏱️ **SLA Watchdog Goroutine:** Runs every `30s` in the background to escalate unhandled `CRITICAL`/`HIGH` tickets after 5 minutes.
- ⚡ **Redis 7:** Sub-millisecond `SETNX` 5-min swap leases, 6-digit OTPs, coach-partitioned `ZSET` priority queues, and `tte:warning:<ticket>` alerts.
- 🐘 **PostgreSQL 16:** System of record with B-Tree indexes, ACID transactions, deterministic `SELECT ... FOR UPDATE` row locks, and `uint64` berth bitmasks.

---

## 4. Deep Dive: Key Engineering Decisions

| Concept | Implementation | Why It Matters |
| :--- | :--- | :--- |
| **Bitwise Seat Availability** | `uint64` segment masks (`(berthMask & reqMask) == 0`) in `pkg/bitmask` | Checks multi-stop berth availability in **~0.5 ns/op** without row joins per hop. |
| **Deadlock-Free Swaps** | Deterministic ID ordering (`MIN(A, B)` then `MAX(A, B)`) before `SELECT ... FOR UPDATE` | Eliminates circular lock waits under concurrent swap confirmations. |
| **Distributed Hold Leases** | Redis `SETNX` (`swap:hold:<id>`) + `swap:otp:<holdKey>` with 5-min TTL | Prevents double-matching the same berth across concurrent requests. |
| **Coach-Partitioned Queues** | Redis Sorted Sets (`tickets:coach:<coachNumber>`) scored `10`–`100` | Isolates each Coach Attendant's queue while prioritizing Medical (`100`) & Women's Safety (`95`). |
| **TTE Escalation Loop** | 30s Goroutine + `tte:warning:<ticket>` + `+50` score bump | Enforces accountability without letting TTEs overwrite physical resolution state. |

---

## 5. Quick Start (Local Development)

### 1. Start PostgreSQL & Redis
```bash
docker compose up -d
```

### 2. Apply Database Schema & Seed Data
```bash
docker exec -i railcompanion-postgres psql -U postgres -d railcompanion < migrations/000001_init_schema.up.sql
docker exec -i railcompanion-postgres psql -U postgres -d railcompanion < migrations/000002_seed_data.sql
docker exec -i railcompanion-postgres psql -U postgres -d railcompanion < migrations/000003_expand_routes_and_occupancy.sql
```

### 3. Run Tests
```bash
go test -v ./...
```

### 4. Build & Start the Server
```bash
go build -o bin/railcompanion cmd/server/main.go
PORT=8080 ./bin/railcompanion
```

Open **`http://localhost:8080/`** in your browser.

---

## 6. Demo Personas

| Role | Name | Credentials / PNR | Details |
| :--- | :--- | :--- | :--- |
| **Passenger** | Priya Singh | `Priya Singh` / `passenger123` (PNR `8291038472`) | Train `18102`, Coach `S1-2` (`MB`), `DLI → GAYA` |
| **Passenger** | Ramesh Sharma | PNR `2819482014` | Senior Citizen (68), Coach `S1-3` (`UB`), `JAT → RNC` |
| **Passenger** | Ankit Verma | PNR `4910284719` | Coach `S1-1` (`LB`), `LDH → CNB` |
| **Coach Assistant** | Rajesh Kumar | `Rajesh Kumar (ATT_S1_01)` / `staffduty@18102` | Train `18102`, Assigned Coach `S1`, Shift `06:00–18:00` |
| **Coach Assistant** | Akash Sharma | `ATT_B1_01` | Train `18102`, Assigned Coach `B1`, Shift `06:00–18:00` |
| **Coach TTE** | TTE R.K. Sharma | `TTE_SHARMA_S1` / `tteduty@18102` | Train `18102`, Responsible Coaches `S1, S2`, Shift `06:00–18:00` |
| **Coach TTE** | TTE S.K. Verma | `TTE_VERMA_B1` / `tteduty@18102` | Train `18102`, Responsible Coaches `B1, B2`, Shift `06:00–18:00` |
| **Head TTE** | Head TTE A.K. Mishra | `HEAD_TTE_18102` / `tteduty@18102` | Train `18102`, All Coaches (Train Superintendent) |

---

## 7. API Endpoints

| Method | Endpoint | Description |
| :--- | :--- | :--- |
| `GET` | `/api/health` | Service health check |
| `GET` | `/api/stations` | List all seeded railway stations |
| `GET` | `/api/routes/split?from=JAT&to=RNC&date=2026-11-28` | Direct & 2-Hop BFS route search |
| `GET` | `/api/pnr?pnr=8291038472` | Live PNR session details |
| `GET` | `/api/swaps/reasons` | Approved polite swap reasons |
| `POST` | `/api/swaps/request` | Submit swap request & run 2/3-way matcher |
| `GET` | `/api/swaps/pending?class=SL` | Open swap requests by coach class |
| `POST` | `/api/swaps/confirm` | Verify shared OTP & execute atomic swap |
| `GET` | `/api/assist/categories` | Assistance categories & priority scores |
| `POST` | `/api/assist/tickets` | Raise ticket & auto-assign staff |
| `GET` | `/api/assist/my-tickets?pnr=8291038472` | Passenger's own tickets & FSM status |
| `GET` | `/api/assist/coach?coach=S1` | Coach-partitioned priority queue |
| `GET` | `/api/assist/escalated?train_id=1&coaches=S1,S2` | Coach-filtered TTE / Head TTE SLA-breached alerts |
| `POST` | `/api/assist/transition` | Advance ticket through 4-stage FSM lifecycle |
| `POST` | `/api/assist/warn` | TTE sends urgent warning to Coach Assistant & bumps priority |
| `POST` | `/api/assist/reassign` | TTE reassigns unresponsive ticket to backup staff |
| `GET` | `/api/radar/vacancies?pnr=8291038472&class=3A` | Mid-journey AC vacancy scan + IRCTC fare diff |
| `POST` | `/api/radar/upgrade` | Atomic seat upgrade & Digital EFT receipt |
