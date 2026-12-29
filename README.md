# VOXPOP

### Every Voice. Every Vote. In Real Time.

VOXPOP is a real-time polling platform where creators build and share polls, audiences vote anonymously without creating accounts, and results stream live over WebSockets.

[![React](https://img.shields.io/badge/React-19-171717?style=flat-square&logo=react&logoColor=F15A24)](https://react.dev/)
[![TypeScript](https://img.shields.io/badge/TypeScript-5-171717?style=flat-square&logo=typescript&logoColor=F15A24)](https://www.typescriptlang.org/)
[![Go](https://img.shields.io/badge/Go-1.27-171717?style=flat-square&logo=go&logoColor=F15A24)](https://go.dev/)
[![Gin](https://img.shields.io/badge/Gin-HTTP-171717?style=flat-square)](https://gin-gonic.com/)
[![MongoDB](https://img.shields.io/badge/MongoDB-8-171717?style=flat-square&logo=mongodb&logoColor=F15A24)](https://www.mongodb.com/)
[![Redis](https://img.shields.io/badge/Redis-7-171717?style=flat-square&logo=redis&logoColor=F15A24)](https://redis.io/)
[![WebSockets](https://img.shields.io/badge/WebSockets-Live-F15A24?style=flat-square)](https://developer.mozilla.org/en-US/docs/Web/API/WebSockets_API)
[![Vercel](https://img.shields.io/badge/Deployed-Vercel-171717?style=flat-square&logo=vercel&logoColor=FAF7F2)](https://voxpop-47.vercel.app/)

**Links:** [Live Demo](https://voxpop-47.vercel.app/) · [GitHub Repository](https://github.com/sanjaysec24/voxpop) · [Backend Health](https://voxpop-backend-p11b.onrender.com/health) · [Backend Readiness](https://voxpop-backend-p11b.onrender.com/ready)

**Contents:** [Screenshots](#application-screenshots) · [Features](#features) · [Tech Stack](#technology-stack) · [Architecture](#system-architecture) · [Voting Flow](#real-time-voting-flow) · [Structure](#project-structure) · [Local Setup](#local-development) · [Env Vars](#environment-variables) · [API](#api-documentation) · [Security](#security-and-engineering-decisions) · [Deployment](#deployment) · [Demo Video](#demo-video)

---

## Application Screenshots

<!-- TODO: Capture and commit the 7 real application screenshots into docs/screenshots/ using the exact filenames below. -->

| View | Preview |
| :--- | :--- |
| **1. Landing Page** (`docs/screenshots/01-landing-page.png`) | <!-- TODO: Add docs/screenshots/01-landing-page.png --> `TODO: Add screenshot — alt="VOXPOP landing page with hero section and creator sign-in"` |
| **2. Creator Dashboard** (`docs/screenshots/02-creator-dashboard.png`) | <!-- TODO: Add docs/screenshots/02-creator-dashboard.png --> `TODO: Add screenshot — alt="VOXPOP creator dashboard showing poll summary cards and recent polls"` |
| **3. Create Poll** (`docs/screenshots/03-create-poll.png`) | <!-- TODO: Add docs/screenshots/03-create-poll.png --> `TODO: Add screenshot — alt="VOXPOP create poll form with options, expiry, and multi-select toggle"` |
| **4. My Polls** (`docs/screenshots/04-my-polls.png`) | <!-- TODO: Add docs/screenshots/04-my-polls.png --> `TODO: Add screenshot — alt="VOXPOP My Polls management view with draft and live filters"` |
| **5. Public Poll / Voting** (`docs/screenshots/05-public-poll-voting.png`) | <!-- TODO: Add docs/screenshots/05-public-poll-voting.png --> `TODO: Add screenshot — alt="VOXPOP public poll voting page accessible without login"` |
| **6. Live Poll Results** (`docs/screenshots/06-live-poll-results.png`) | <!-- TODO: Add docs/screenshots/06-live-poll-results.png --> `TODO: Add screenshot — alt="VOXPOP real-time poll results updating via WebSockets"` |
| **7. Explore Polls / Analytics** (`docs/screenshots/07-explore-polls-analytics.png`) | <!-- TODO: Add docs/screenshots/07-explore-polls-analytics.png --> `TODO: Add screenshot — alt="VOXPOP public poll discovery feed and creator analytics charts"` |

---

## Features

- **Creator Authentication**: Signup and login backed by `bcrypt` password hashing and HS256 JWT tokens.
- **Poll Lifecycle Management**: Create drafts, edit draft polls, publish to generate unique public `/p/:slug` URLs, and soft-delete polls.
- **Anonymous Audience Voting**: Vote on published polls without signing up, supporting both single-choice and multiple-choice (`allowMultipleSelections`) polls.
- **Duplicate-Vote Prevention**: Enforced server-side per browser identity using an HMAC-signed `HttpOnly` cookie (`voxpop_voter`) paired with a unique MongoDB `(poll_id, voter_id)` index. *Note: This restricts one vote per browser identity, not one vote per human.*
- **Real-Time Results**: Live vote updates broadcast via Redis Pub/Sub and Gorilla WebSockets, with automatic reconnect and authoritative `results_snapshot` recovery.
- **Public Poll Discovery & Smart Search**: Browse community polls, filter by `Live Now`, `Ending Soon`, or `Most Voted`, and search by question, description, creator display name, slug, or pasted `/p/:slug` link.
- **Creator Profile & Settings**: Persistent creator profile (`GET`/`PUT /api/users/me`), profile completeness scoring, workspace/notification preferences, and password updates.
- **Notification Center**: Persistent creator notifications (`account_welcome`, `poll_published`, `poll_deleted`, `password_changed`) respecting saved preferences, with unread counts, mark-read, and delete actions.
- **Creator Analytics**: Aggregated poll counts, total votes, average votes per eligible poll, and option-level Recharts visualizations derived from real backend data.
- **Responsive UI**: Cream (`#FAF7F2`), orange (`#F15A24`), and dark charcoal (`#171717`) interface designed for desktop and mobile.

---

## Technology Stack

| Layer | Technologies |
| :--- | :--- |
| **Frontend** | React 19, TypeScript, Vite 8, Tailwind CSS 4, Framer Motion, Recharts, Lucide React |
| **Backend** | Go, Gin (`gin-gonic/gin`, `gin-contrib/cors`), `godotenv` |
| **Database** | MongoDB 8 (`go.mongodb.org/mongo-driver/v2`) |
| **Real-time** | Redis 7 (`github.com/redis/go-redis/v9`), WebSockets (`gorilla/websocket`) |
| **Authentication** | HS256 JWT (`golang-jwt/jwt/v5`), `bcrypt` (`golang.org/x/crypto/bcrypt`), `HttpOnly` signed voter cookie |
| **Deployment** | Vercel (Frontend), Render (Backend Docker), MongoDB Atlas, Upstash Redis |

---

## System Architecture

<img width="1672" height="941" alt="VOXPOP Real-Time Polling Architecture (1)" src="https://github.com/user-attachments/assets/01426a10-8e21-47f8-a2ce-cd1eae0e4163" />

```text
Audience / Creator
  └──► React Frontend (Vercel)
         ├── REST API (HTTPS + Bearer JWT / credentials: 'include')
         └── WebSocket (WSS /ws/polls/:slug)
                └──► Go + Gin Backend (Render)
                       ├── MongoDB 8 (users, polls, votes, settings, notifications)
                       └── Redis 7 (atomic vote counters + Pub/Sub broadcast)
```

<!-- TODO: Add an exported architecture diagram at docs/architecture.png and embed it here: ![VOXPOP System Architecture](docs/architecture.png) -->

---

## Real-Time Voting Flow

1. An audience member submits a vote (`POST /api/public/polls/:slug/vote`) with `credentials: 'include'`.
2. The backend validates the poll status, expiry, selected option IDs, and the HMAC-signed `voxpop_voter` cookie.
3. The vote is durably inserted into **MongoDB** first (the persistent source of truth), where a unique `(poll_id, voter_id)` index rejects duplicate votes with `409 Conflict`.
4. **Redis** atomic counters (`TxPipeline`) are incremented for the poll and selected options.
5. **Redis Pub/Sub** publishes an update event to `voxpop:poll:{pollID}:events`.
6. The backend WebSocket Hub broadcasts the updated authoritative results to all clients in that poll's room.
7. Connected clients update progress bars and vote totals immediately without refreshing.
8. Clients that reconnect receive a fresh `results_snapshot` from the server so missed updates are healed automatically.

---

## Project Structure

```text
VOXPOP/
├── backend/
│   ├── cmd/api/                 # API server entrypoint (main.go)
│   ├── internal/
│   │   ├── config/              # Env loading and production validation
│   │   ├── database/            # MongoDB & Redis (TCP + rediss:// TLS) clients
│   │   ├── handlers/            # Auth, Poll, Vote, User, Settings, Notification, WS handlers
│   │   ├── middleware/          # JWT auth & per-IP rate limiting
│   │   ├── models/              # Domain & API models
│   │   ├── repositories/        # MongoDB persistence & indexes
│   │   ├── routes/              # Gin route group registration
│   │   ├── services/            # Business logic, Redis counters, Pub/Sub
│   │   ├── validators/          # Request validation
│   │   └── ws/                  # WebSocket Hub, rooms, heartbeats
│   ├── Dockerfile               # Multi-stage non-root Go container
│   ├── docker-compose.yml       # Local MongoDB 8 & Redis 7
│   └── .env.example
├── frontend/
│   ├── src/
│   │   ├── assets/              # Logos & UI illustrations
│   │   ├── components/          # Dashboard, Explore, Poll, Profile, Settings UI
│   │   ├── contexts/            # AuthContext
│   │   ├── pages/               # Landing, Dashboard, Explore, PublicPoll, Profile, Settings
│   │   ├── services/            # apiClient, auth, polls, voting, WS, analytics, notifications
│   │   ├── types/               # TypeScript interfaces
│   │   └── utils/               # Routing & formatting helpers
│   ├── Dockerfile               # Multi-stage Vite + Nginx SPA container
│   ├── nginx.conf               # SPA try_files fallback
│   └── .env.example
├── docs/screenshots/            # Application screenshot assets (TODO)
├── .gitignore
└── README.md
```

---

## Local Development

### Prerequisites
- Go `1.27+` (or `GOTOOLCHAIN=auto`)
- Node.js `20+` and npm
- Docker & Docker Compose (for local MongoDB 8 and Redis 7)

### 1. Clone the Repository
```bash
git clone https://github.com/sanjaysec24/voxpop.git
cd voxpop
```

### 2. Start MongoDB 8 and Redis 7
```bash
cd backend
docker compose up -d
```

### 3. Configure and Run the Backend (`:8080`)
Create `backend/.env` from `backend/.env.example` (set a random `JWT_SECRET` of at least 32 characters):
- **macOS / Linux:** `cp .env.example .env`
- **Windows (PowerShell):** `Copy-Item .env.example .env`

```bash
go mod download
go run ./cmd/api
```

### 4. Configure and Run the Frontend (`:3000`)
In a new terminal from the repository root:
- **macOS / Linux:** `cd frontend && cp .env.example .env.local`
- **Windows (PowerShell):** `cd frontend; Copy-Item .env.example .env.local`

```bash
npm install
npm run dev
```

Open `http://localhost:3000`.

### Verification Commands
```bash
# Frontend
cd frontend && npm run lint && npm run build

# Backend (with local MongoDB and Redis running)
cd backend && go vet ./... && go build ./... && go test -count=1 ./...
```

---

## Environment Variables

Never commit `.env` or `.env.local` files or expose real credentials.

| Variable | Side | Local Example | Production Notes |
| :--- | :--- | :--- | :--- |
| `APP_ENV` | Backend | `development` | Set to `production` to enforce strict checks |
| `PORT` | Backend | `8080` | Assigned by host (e.g. Render `PORT`) |
| `MONGODB_URI` | Backend | `mongodb://localhost:27017` | Managed MongoDB URI (non-localhost in prod) |
| `MONGODB_DATABASE` | Backend | `voxpop` | Target database name |
| `REDIS_ADDR` | Backend | `localhost:6379` | `host:port` or `rediss://...` TLS URL in prod |
| `REDIS_PASSWORD` | Backend | *(empty)* | Required if not embedded in `REDIS_ADDR` |
| `REDIS_DB` | Backend | `0` | Redis logical DB index |
| `JWT_SECRET` | Backend | `<32+_char_random_secret>` | Cryptographically random, >= 32 chars |
| `FRONTEND_URL` | Backend | `http://localhost:3000` | Exact `https://` frontend origin (no trailing `/`) |
| `VITE_API_BASE_URL` | Frontend | `http://localhost:8080` | Public HTTPS API URL at Vite build time |
| `VITE_WS_BASE_URL` | Frontend | `ws://localhost:8080` | Public WSS WebSocket URL at Vite build time |

---

## API Documentation

### Authentication (Public)
| Method | Endpoint | Auth | Description |
| :--- | :--- | :--- | :--- |
| `POST` | `/api/auth/signup` | Public | Register creator and issue 24h JWT |
| `POST` | `/api/auth/login` | Public | Authenticate creator and issue 24h JWT |

### Poll Management (Creator)
| Method | Endpoint | Auth | Description |
| :--- | :--- | :--- | :--- |
| `POST` | `/api/polls` | Bearer JWT | Create a `draft` poll |
| `GET` | `/api/polls` | Bearer JWT | List creator's polls (`page`, `limit`, `status`) |
| `GET` | `/api/polls/:id` | Bearer JWT | Get creator-owned poll by ObjectID |
| `PUT` | `/api/polls/:id` | Bearer JWT | Update a `draft` poll (`409` if published) |
| `DELETE` | `/api/polls/:id` | Bearer JWT | Soft-delete a creator-owned poll |
| `POST` | `/api/polls/:id/publish` | Bearer JWT | Publish a `draft` poll and return `slug` |

### Public Polls, Voting & Results
| Method | Endpoint | Auth | Description |
| :--- | :--- | :--- | :--- |
| `GET` | `/api/public/polls` | Public | Paginated community feed (`search`, `status`, `sort`) |
| `GET` | `/api/public/polls/:slug` | Public | Public poll details by slug |
| `POST` | `/api/public/polls/:slug/vote` | Public + Cookie | Submit vote (`optionIds`); sets/reads `voxpop_voter` |
| `GET` | `/api/public/polls/:slug/results` | Public | Authoritative vote counts and percentages |

### User Profile & Settings
| Method | Endpoint | Auth | Description |
| :--- | :--- | :--- | :--- |
| `GET` | `/api/users/me` | Bearer JWT | Get creator profile and completeness score |
| `PUT` | `/api/users/me` | Bearer JWT | Update allowed creator profile fields |
| `GET` | `/api/users/me/settings` | Bearer JWT | Get creator workspace and notification settings |
| `PUT` | `/api/users/me/settings` | Bearer JWT | Update creator settings (`DisallowUnknownFields`) |
| `POST` | `/api/users/me/password` | Bearer JWT | Verify current password and update hash |

### Notifications
| Method | Endpoint | Auth | Description |
| :--- | :--- | :--- | :--- |
| `GET` | `/api/notifications` | Bearer JWT | List notifications (`page`, `limit`, `unread`) |
| `GET` | `/api/notifications/unread-count` | Bearer JWT | Get creator's unread notification count |
| `PATCH` | `/api/notifications/:id/read` | Bearer JWT | Mark one notification as read |
| `PATCH` | `/api/notifications/read-all` | Bearer JWT | Mark all creator notifications as read |
| `DELETE` | `/api/notifications/:id` | Bearer JWT | Delete a creator-owned notification |

### Health, Readiness & WebSocket
| Method | Endpoint | Auth | Description |
| :--- | :--- | :--- | :--- |
| `GET` | `/health` | Public | API liveness check |
| `GET` | `/ready` | Public | MongoDB and Redis readiness check |
| `GET` | `/ws/polls/:slug` | Public | Live WebSocket stream (`results_snapshot`, `vote_update`, `poll_closed`, `poll_expired`) |

---

## Security and Engineering Decisions

- **JWT & Password Hashing**: Creator tokens use HS256 with explicit algorithm validation and 24-hour expiry; passwords are hashed with `bcrypt` and never returned or logged.
- **Input Validation & Ownership Isolation**: All payloads are validated server-side before database writes, and creator endpoints scope queries by the JWT `userID`.
- **Anonymous Voter Cookie**: `voxpop_voter` is HMAC-SHA256 signed and `HttpOnly`. In `APP_ENV=production`, it sets `Secure=true` and `SameSite=None` to support cross-origin credentialed requests (`credentials: 'include'`).
- **MongoDB Durability & Redis Speed**: MongoDB stores all authoritative votes and enforces uniqueness; Redis provides atomic counters and Pub/Sub fan-out, reconciling from MongoDB on cache misses.
- **WebSocket Reconnection**: Clients reconnect with exponential backoff and receive a fresh `results_snapshot` on connect; empty poll rooms are cleaned up automatically.
- **Production Hardening**: `APP_ENV=production` rejects missing/localhost `MONGODB_URI`, `REDIS_ADDR`, or non-HTTPS `FRONTEND_URL` at startup, and restricts both CORS and WebSocket `Origin` checks strictly to `FRONTEND_URL`.

---

## Deployment

| Component | Platform | URL / Endpoint |
| :--- | :--- | :--- |
| **Frontend** | Vercel | https://voxpop-47.vercel.app/ |
| **Backend** | Render (Docker via `backend/Dockerfile`) | https://voxpop-backend-p11b.onrender.com |
| **Database** | MongoDB Atlas | Managed cluster (`MONGODB_URI`) |
| **Real-time Cache / Pub/Sub** | Upstash Redis | Managed TLS Redis (`rediss://` in `REDIS_ADDR`) |

- **Liveness**: https://voxpop-backend-p11b.onrender.com/health
- **Readiness**: https://voxpop-backend-p11b.onrender.com/ready
- *Note*: On Render's free tier, the backend container may spin down after 15 minutes of inactivity; the first request after idle periods may take ~30–60 seconds to cold-start.

---

## Demo Video

[Watch the VOXPOP Project Demonstration](ADD_YOUR_UNLISTED_YOUTUBE_OR_GOOGLE_DRIVE_VIDEO_LINK_HERE)

What the demonstration covers:
- End-to-end application walkthrough (creator auth, poll publishing, Explore, and profile/settings).
- Real-time anonymous voting across multiple browser sessions via WebSockets.
- System architecture (React + Go/Gin + MongoDB + Redis Pub/Sub).
- Biggest engineering challenge (consistent MongoDB-first vote persistence with atomic Redis counters and WebSocket snapshot recovery).
- AI-assisted development workflow.

---

**VOXPOP — Every Voice. Every Vote. In Real Time.**

*Developed as part of the GUVI/HCL internship assignment.*
