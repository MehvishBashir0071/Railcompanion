# 🚆 RailCompanion

**RailCompanion** is a production-styled, full-stack railway passenger & operations platform built in **Go**, **PostgreSQL 16**, **Redis 7**, and **Vanilla JS/CSS**, deployed live on Render (`https://railcompanion-1.onrender.com`) and designed to solve real-world Indian Railways travel friction across four core modules:

1. **Find Your Route (`SplitRoute`)** — 2-Hop BFS graph pathfinding with layover constraints and sub-nanosecond **64-bit `uint64` bitmask** seat availability checks.
2. **Berth Swap (`BerthSwap`)** — Peer-to-peer berth exchange featuring **2-way bilateral** and **3-way circular cycle DFS** matching, **Redis `SETNX` 5-minute hold leases**, shared 6-digit handshake OTPs, and **deadlock-free PostgreSQL row-level locking** (`SELECT ... FOR UPDATE` with deterministic ID sorting).
3. **Coach Assistance (`CoachAssist`)** — **3-role portal** (Passenger, Coach Assistant, and Coach-wise TTE / Head TTE) with **coach-partitioned Redis Sorted Sets** (`tickets:coach:<coach>`), zero-delay staff auto-assignment, **`WOMEN_SAFETY_ALERT`** (Score `95.0` $\rightarrow$ RPF Escort), **4-stage Finite State Machine (FSM)** (`ASSIGNED → OPEN → IN_PROGRESS → RESOLVED`), a **30s background SLA Watchdog Goroutine**, and **TTE urgent warnings & staff reassignment**.
4. **Upgrade Your Seat (`VacantRadar`)** — Mid-journey vacant AC berth scanner using 64-bit bitmasks, official **Indian Railways telescopic tariff difference calculation**, and atomic 1-click upgrades issuing a **Digital Excess Fare Ticket (EFT)** receipt.

---

## 🏛️ System Architecture

```text
                        ┌────────────────────────────────────┐
                        │  Browser SPA (Passenger, Coach     │
                        │  Assistant & TTE Duty Portals)     │
                        └─────────────────┬──────────────────┘
                                          │ HTTP / REST + CORS
                                          ▼
                        ┌────────────────────────────────────┐
                        │    Go HTTP Server (cmd/server)     │
                        │      net/http Mux + Middleware     │
                        └─────────────────┬──────────────────┘
                                          │
       ┌──────────────────┬───────────────┴───────────────┬──────────────────┐
       ▼                  ▼                               ▼                  ▼
┌─────────────┐   ┌──────────────┐               ┌──────────────┐   ┌──────────────┐
│   Route     │   │     Swap     │               │    Assist    │   │   Upgrade    │
│ Controller  │   │  Controller  │               │  Controller  │   │  Controller  │
└──────┬──────┘   └──────┬───────┘               └──────┬───────┘   └──────┬───────┘
       │                 │                              │                  │
       ▼                 ▼                              ▼                  ▼
┌─────────────┐   ┌──────────────┐               ┌──────────────┐   ┌──────────────┐
│ SplitRoute  │   │  BerthSwap   │               │ CoachAssist  │   │ VacantRadar  │
│  Service    │   │   Service    │               │   Service    │   │   Service    │
│ (2-Hop BFS) │   │ (2/3-Way DFS)│               │  (FSM + SLA) │   │ (IRCTC Math) │
└──────┬──────┘   └──────┬───────┘               └──────┬───────┘   └──────┬───────┘
       │                 │                              │                  │
       │                 ├──────────────┐               │  ┌───────────────┤
       │                 ▼              ▼               ▼  ▼               │
       │          ┌────────────┐ ┌─────────────┐ ┌──────────────┐          │
       │          │   Redis    │ │  Redis PQ   │ │ SLA Watchdog │          │
       │          │ Hold Lease │ │ Sorted Sets │ │  Goroutine   │          │
       │          │  (SETNX)   │ │  (Coach)    │ │   (30s Tick) │          │
       │          └────────────┘ └─────────────┘ └──────────────┘          │
       ▼                                                                   ▼
┌─────────────────────────────────────────────────────────────────────────────────┐
│                     PostgreSQL 16 (ACID Transactions & Locks)                   │
│   stations • trains • train_schedule_stations • coaches • berths • pnr_sessions │
│          berth_allocations (uint64 bitmasks) • swap_requests • service_tickets  │
└─────────────────────────────────────────────────────────────────────────────────┘
```

---

## ⚙️ Key Engineering Highlights

| Concept | Implementation | Why It Matters |
| :--- | :--- | :--- |
| **Bitwise Seat Availability** | `uint64` segment masks (`(berthMask & reqMask) == 0`) in `pkg/bitmask` | Checks multi-stop berth availability in **~0.5 ns/op** without row joins per hop. |
| **Deadlock-Free Swaps** | Deterministic ID ordering (`MIN(A, B)` then `MAX(A, B)`) before `SELECT ... FOR UPDATE` | Eliminates circular lock waits under concurrent swap confirmations. |
| **Distributed Hold Leases** | Redis `SETNX` (`swap:hold:<id>`) + `swap:otp:<holdKey>` with 5-min TTL | Prevents double-matching the same berth across concurrent requests. |
| **Coach-Partitioned Queues** | Redis Sorted Sets (`tickets:coach:<coachNumber>`) scored by urgency (`20`–`100`) | Isolates each Coach Attendant's queue while prioritizing Medical (`100`) & Women's Safety (`95`). |
| **Background SLA Watchdog** | Go goroutine ticking every `30s` scanning overdue `OPEN`/`ASSIGNED` tickets | Automatically escalates unattended emergencies to `tickets:escalated:train:<trainID>`. |

---

## 🛠️ Tech Stack

- **Backend:** Go (`net/http`, `database/sql`, `lib/pq`, `go-redis/v9`)
- **Database:** PostgreSQL 16 (B-Tree indexes, ACID row locks, bitmask persistence)
- **Cache & Queues:** Redis 7 (AOF persistence, Sorted Sets, `SETNX` TTL leases)
- **Frontend:** Vanilla HTML5, CSS3, ES6+ JavaScript (Zero framework overhead)
- **Infrastructure:** Docker & Docker Compose

---

## 🚀 Quick Start (Local Development)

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

Open **`http://127.0.0.1:8080/`** in your browser.

---

## 🧪 Demo Personas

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

## 📡 API Endpoints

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
