# PulsePoll — Live Audience Polling Tool

A production-grade, real-time polling application built for the **GUVI HCL Developer Internship** task. Creators launch polls behind JWT authentication, share a short `/p/:slug` link or scannable QR code, and watch audience votes stream in instantaneously across connected viewers with zero page refreshes.

**Live Demo:** https://pulsepoll-tan.vercel.app  
**API Health:** https://pulsepoll-backend-8lgc.onrender.com/api/health

---

## Features

- **Creator Authentication:** Signup/login with `bcrypt` (cost 12) + HS256 JWT middleware. Unauthenticated users cannot create or manage polls; creators can only toggle/delete polls they own.
- **Poll Management Dashboard:** Create polls with 2–10 unique options, optional auto-close expiration timer, and a toggle for **"Show live results before voting"**. Track live votes, live viewers, open/closed/expired status, and delete with confirmation.
- **Frictionless Sharing & Voting:** Short `/p/:slug` URLs, one-click copy link, downloadable **QR Code** (PNG), and **Fullscreen Presentation Mode**. Audience members vote with zero signup.
- **True Real-Time Updates:** Instant WebSocket broadcasts for votes, active viewer presence, poll open/close transitions, and deletions—with smooth animated progress bars and automatic exponential-backoff reconnection.
- **Hardened Server-Side Validation & Resilience:** Strict Gin + business-rule validation (`400`, `401`, `403`, `404`, `409`, `429`), proxy-aware client IP extraction, strict CORS & WebSocket `CheckOrigin`, and graceful shutdown that drains pending durable vote writes.

---

## Architecture

```mermaid
flowchart LR
    subgraph Clients["Clients (Browser / Mobile)"]
        Creator["Creator Dashboard<br/>(JWT Auth)"]
        Audience["Audience Viewers<br/>(/p/:slug, No Account)"]
    end

    subgraph Backend["Go + Gin Server"]
        REST["REST API<br/>Auth · Polls · Vote"]
        Hub["WebSocket Hub<br/>(Lazy Per-Poll Rooms)"]
        Sync["Async Persistence Worker<br/>(Drains on Shutdown)"]
    end

    subgraph Redis["Redis (Upstash TLS / Local)"]
        Counters["Hash: poll:{id}:votes<br/>(HINCRBY Atomic)"]
        Dedup["Set: poll:{id}:voters<br/>(SADD Dedup) & Rate Limits"]
        Presence["ZSet: poll:{id}:viewers<br/>(Active Presence)"]
        PubSub["Pub/Sub<br/>poll:{id}:updates"]
    end

    subgraph Mongo["MongoDB (Atlas / Local)"]
        Users[("users")]
        Polls[("polls")]
        Votes[("votes")]
    end

    Creator -->|"HTTPS REST (JWT)"| REST
    Audience -->|"POST /vote (X-Voter-Token)"| REST
    Audience <-->|"WSS /ws/polls/:slug"| Hub
    Creator <-->|"WSS /ws/polls/:slug"| Hub

    REST -->|"1. Rate Limit & SADD Dedup"| Dedup
    REST -->|"2. HINCRBY Atomic Vote"| Counters
    REST -->|"3. Publish Event"| PubSub
    REST -->|"4. Enqueue Durable Write"| Sync
    REST -->|"CRUD & Hydrate on Miss"| Mongo
    Sync -->|"Insert Vote + $inc Count"| Mongo

    Hub -->|"Join / Refresh / Leave"| Presence
    PubSub -->|"Horizontal Fan-Out"| Hub
```

---

## How Every Layer Does Real Work

| Layer | Technology | Responsibilities |
|---|---|---|
| **Frontend** | React 18, Vite, TypeScript, Tailwind CSS | Creator auth/dashboard, dynamic poll builder, `qrcode.react` Share/Present modal, animated result bars, `useVoterToken` UUID identity, and `usePollWebSocket` with exponential backoff + REST re-sync. |
| **Backend** | Go 1.22+, Gin, `gorilla/websocket` | Layered architecture (`config`, `models`, `repository`, `service`, `realtime`, `middleware`, `handlers`). Enforces validation, `bcrypt`/JWT auth, ownership checks, WS origin validation, proxy-aware IP extraction, and per-client hidden-results masking. |
| **Realtime** | Redis (`go-redis/v9`, `rediss://` TLS) | **1. Atomic counters:** `HINCRBY poll:{id}:votes {optId} 1`. **2. Pub/Sub fan-out:** `poll:{id}:updates` for horizontal scaling. **3. Dedup & rate limits:** `SADD poll:{id}:voters` + fixed-window IP counters. **4. Live presence:** ZSet with heartbeat pruning (publishes only when count changes). **5. Batched dashboard reads:** `MGET` + single pipeline (no N+1). **6. Cache-miss hydration:** `SETNX`-locked `EnsureHydrated` restores both votes and voters from MongoDB. |
| **Database** | MongoDB (`mongo-driver`) | Durable system of record for `users` (unique email), `polls` (unique slug, creator index, durable option snapshots), and `votes` (unique `(poll_id, voter_hash)` audit trail used to re-hydrate Redis after restarts). |

---

## Key Technical Decisions & Trade-offs

1. **Redis Hot Path + Async MongoDB Sync:** Votes hit Redis atomically (`SADD` + `HINCRBY`) and broadcast over Pub/Sub immediately without waiting on MongoDB round-trips. A bounded background worker persists durable votes and increments counts in MongoDB, draining cleanly on `SIGINT`/`SIGTERM`. Trade-off: brief eventual consistency window between Redis and MongoDB, mitigated by `EnsureHydrated` on cache miss and graceful drain on shutdown.
2. **Anonymous `X-Voter-Token` Dedup vs. Mandatory Audience Login:** Live polling requires near-zero friction—forcing attendees to sign up kills participation. Each browser persists a UUID v4 `X-Voter-Token` hashed with `poll_id` (SHA-256) and guarded in both Redis (`SADD`) and MongoDB (unique index), paired with per-IP rate limiting (`429`).
3. **Lazy Redis Pub/Sub Subscriptions:** The WebSocket Hub subscribes to `poll:{id}:updates` only when the first viewer connects to a poll room and cancels/unsubscribes when the last viewer leaves—keeping Redis connection and message overhead proportional to active polls.
4. **Server-Side WebSocket Masking (`show_results_before_vote: false`):** Rather than hiding counts only in CSS, the Hub filters every `snapshot` and `vote_update` payload per client. Unvoted non-creators receive `total_votes` and `results_hidden: true` with option counts omitted; their own socket unlocks the instant their vote lands.
5. **Dynamic Effective Expiry Status:** `Poll.EffectiveStatus(now)` computes `"closed"` whenever `status == "closed"` or `expires_at <= now`, ensuring expired polls lock automatically across REST and WebSocket snapshots without requiring a background cron job.

---

## Project Structure

```text
/
├── docker-compose.yml        # Local MongoDB 7 + Redis 7
├── render.yaml               # Render deployment blueprint (Go backend)
├── backend/
│   ├── Dockerfile            # Multi-stage static binary, non-root runtime
│   ├── .env.example
│   ├── cmd/server/main.go    # Server bootstrap & graceful shutdown
│   └── internal/
│       ├── config/           # Env loading, multi-origin & trailing-slash normalization
│       ├── models/           # Domain models, DTOs, EffectiveStatus, AppError
│       ├── repository/       # MongoDB repositories + idempotent indexes
│       ├── realtime/         # Redis store (counters, hydration, Pub/Sub) + WS Hub
│       ├── service/          # Auth & Poll business rules + async persist worker
│       ├── middleware/       # CORS, JWT auth, proxy-aware client IP extraction
│       └── handlers/         # REST + WebSocket + Health handlers & tests
└── frontend/
    ├── .env.example
    ├── vercel.json           # SPA rewrite fallback for /p/:slug
    └── src/
        ├── api/              # Typed fetch client, auth/poll endpoints, WS URL helper
        ├── context/          # AuthContext, ToastContext
        ├── hooks/            # usePollWebSocket, useVoterToken
        ├── components/       # Navbar, PollCard, ShareModal (QR), ResultBars, Dialogs
        └── pages/            # Landing, Login, Signup, Dashboard, CreatePoll, LivePoll
```

---

## Local Development

### 1. Start MongoDB & Redis
```bash
docker compose up -d
```

### 2. Run the Go Backend
```bash
cd backend
cp .env.example .env
go mod tidy
go run ./cmd/server
```
Backend runs on `http://localhost:8080` (`GET /api/health` checks MongoDB + Redis).

### 3. Run the React Frontend
```bash
cd frontend
cp .env.example .env
npm install
npm run dev
```
Frontend runs on `http://localhost:5173`.

### 4. Run Tests & Production Builds
```bash
# Backend
cd backend
go vet ./...
go test -race -v ./...
go build ./cmd/server

# Frontend
cd frontend
npx tsc --noEmit
npm run build
```

---

## Deployment Guide

### 1. Database & Redis
- **MongoDB Atlas:** Create a free M0 cluster, allow network access (`0.0.0.0/0` for Render or your outbound IPs), and copy the `mongodb+srv://...` connection string.
- **Upstash Redis:** Create a free Redis database and copy the TLS URL (`rediss://default:<password>@<host>:6379`).

### 2. Backend on Render
Use the included `render.yaml` Blueprint (or create a Docker Web Service pointing to `./backend/Dockerfile` with context `./backend` and health check `/api/health`).

Set these environment variables:
- `GIN_MODE=release`
- `MONGODB_URI=<your MongoDB Atlas URI>`
- `MONGODB_DB=pulsepoll`
- `REDIS_URL=<your Upstash rediss:// URL>`
- `JWT_SECRET=<auto-generated or strong 32+ char secret>`
- `FRONTEND_URL=<your Vercel URL, e.g. https://pulsepoll.vercel.app>` (comma-separated for multiple origins; trailing slashes are normalized automatically)

### 3. Frontend on Vercel
Import the repo with **Root Directory** set to `frontend` (`vercel.json` handles `/p/:slug` SPA rewrites automatically).

Set this environment variable:
- `VITE_API_URL=<your Render backend URL, e.g. https://pulsepoll-backend.onrender.com>`
  *(WebSocket URL `wss://...` is derived automatically from `https://` `VITE_API_URL`; optionally set `VITE_WS_URL` to override.)*
