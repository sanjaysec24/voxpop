# VOXPOP — Every Voice. Every Vote. In Real Time.

VOXPOP is a real-time polling web application where creators authenticate, create and publish polls, share public links (`/p/:slug`), and watch audience votes stream live via WebSockets.

---

## Architecture Overview

```
Frontend (React 19 + TypeScript + Vite 8 + Tailwind CSS 4)  :3000
   │
   ├── REST API (fetch + credentials: 'include' + Bearer JWT) ──► Go + Gin (:8080)
   │                                                                 ├── MongoDB 8 (users, polls, votes)
   └── WebSocket (/ws/polls/:slug, gorilla/websocket) ───────────►   └── Redis 7 (atomic counters + Pub/Sub)
```

### Technology Stack
- **Frontend**: React 19, TypeScript, Vite 8, Tailwind CSS 4, Framer Motion, Recharts, Lucide React
- **Backend**: Go (`voxpop/backend`), Gin, `gorilla/websocket`, `golang-jwt/jwt/v5`, `golang.org/x/crypto/bcrypt`, `godotenv`
- **Databases**: MongoDB 8 (`go.mongodb.org/mongo-driver/v2`), Redis 7 (`github.com/redis/go-redis/v9`)

---

## Local Setup & Run Instructions

### 1. Start MongoDB 8 and Redis 7
```powershell
cd C:\Users\admin\VOXPOP\backend
docker compose up -d
```

### 2. Configure & Start Backend
Copy `backend/.env.example` to `backend/.env` and set a strong `JWT_SECRET` (at least 32 characters):
```ini
APP_ENV=development
PORT=8080
MONGODB_URI=mongodb://localhost:27017
MONGODB_DATABASE=voxpop
REDIS_ADDR=localhost:6379
REDIS_PASSWORD=
REDIS_DB=0
JWT_SECRET=replace_with_a_strong_random_secret_at_least_32_characters
FRONTEND_URL=http://localhost:3000
```
Run the API server:
```powershell
cd C:\Users\admin\VOXPOP\backend
go run ./cmd/api
```

### 3. Configure & Start Frontend
Copy `frontend/.env.example` to `frontend/.env.local` (already configured for local development):
```ini
VITE_API_BASE_URL=http://localhost:8080
VITE_WS_BASE_URL=ws://localhost:8080
```
Install dependencies and start Vite:
```powershell
cd C:\Users\admin\VOXPOP\frontend
npm install
npm run dev
```
Open `http://localhost:3000`.

---

## API Overview

### Health & Readiness
- `GET /health` — API liveness check (`200 OK`).
- `GET /ready` — Readiness check pinging MongoDB and Redis (`200 OK` when both are up, `503 Service Unavailable` otherwise, without exposing credentials or connection strings).

### Creator Authentication (Public, rate-limited `20/min/IP`)
- `POST /api/auth/signup` — Register creator (`name`, `email`, `password`), returns 24h HS256 `accessToken` and `user`.
- `POST /api/auth/login` — Authenticate creator, returns `accessToken` and `user`.

### Creator Poll Management (JWT `Authorization: Bearer <token>`)
- `POST /api/polls` — Create a `draft` poll (`question`, optional `description`, `options`, `allowMultipleSelections`, `expiresAt`).
- `GET /api/polls` — List creator's non-deleted polls (`page`, `limit`, `status`).
- `GET /api/polls/:id` — Get poll by ObjectID (owner-isolated).
- `PUT /api/polls/:id` — Update a `draft` poll (`409` if published/closed).
- `DELETE /api/polls/:id` — Soft-delete poll (`status: "deleted"`).
- `POST /api/polls/:id/publish` — Publish a `draft` poll and return `slug` and `publicUrl`.

### Creator Profile & Account Settings (JWT `Authorization: Bearer <token>`)
- `GET /api/users/me` — Get authenticated creator profile and completeness score.
- `PUT /api/users/me` — Update allowed creator profile fields.
- `GET /api/users/me/settings` — Get creator workspace, poll default, notification, appearance, and sharing settings (returns sensible defaults for new users).
- `PUT /api/users/me/settings` — Persist creator settings in MongoDB (`DisallowUnknownFields()` + enum validation).
- `POST /api/users/me/password` — Verify current password with bcrypt, update password hash, and emit a `password_changed` notification.

### Creator Notifications (JWT `Authorization: Bearer <token>`)
- `GET /api/notifications` — List creator notifications newest-first (`page`, `limit`, `unread=true`).
- `GET /api/notifications/unread-count` — Get actual unread notification count.
- `PATCH /api/notifications/:id/read` — Mark a single creator-owned notification as read.
- `PATCH /api/notifications/read-all` — Mark all creator-owned notifications as read.
- `DELETE /api/notifications/:id` — Delete a creator-owned notification.

**Notification Model & Real Events:**
- `Notification` fields: `id`, `type`, `title`, `message`, `pollId`, `pollSlug`, `isRead`, `createdAt` (`userId` is stored in MongoDB and never exposed).
- Supported event types emitted from real backend actions: `account_welcome` (signup), `poll_published` (publish), `poll_deleted` (soft delete), `password_changed` (password change).

### Public Audience Polling & Results (Public, no JWT)
- `GET /api/public/polls` — Public poll directory with search, status/filter tabs, sorting, and pagination.
- `GET /api/public/polls/:slug` — Public poll details (`published` only; expired returns `status: "closed"`, `isExpired: true`).
- `POST /api/public/polls/:slug/vote` — Submit `{ "optionIds": ["..."] }` (`120/min/IP`). Uses `credentials: 'include'` for the `HttpOnly` signed `voxpop_voter` cookie.
- `GET /api/public/polls/:slug/results` — Authoritative results (`240/min/IP`).

### Real-Time WebSocket
- `GET /ws/polls/:slug` — Public read-only WebSocket (`60/min/IP`). Sends `results_snapshot` on connect, `vote_update` on accepted votes (via Redis Pub/Sub `voxpop:poll:{pollID}:events`), `poll_closed`, `poll_expired`, and `error`.

---

## Anonymous Voting & Consistency Architecture
- **Anonymous Identity**: The backend issues an HMAC-SHA256 signed `HttpOnly` cookie (`voxpop_voter`). MongoDB enforces one vote per `(poll_id, voter_id)` via unique compound index `idx_votes_poll_voter_unique`. *Note: This enforces one vote per browser identity, not one human, one vote.*
- **MongoDB-First + Redis Atomic Counters**: Votes are durably inserted into MongoDB first, then Redis (`voxpop:poll:{pollID}:votes` hash + `voxpop:poll:{pollID}:total` counter) is updated atomically via `TxPipeline`. On Redis read/write failure, counts are reconciled from MongoDB.
- **WebSocket Delivery**: Redis Pub/Sub provides at-most-once delivery; on reconnect, the WebSocket Hub broadcasts an authoritative `results_snapshot` from MongoDB/Redis to heal any missed updates.

---

## Testing Commands
**Frontend:**
```powershell
cd C:\Users\admin\VOXPOP\frontend
npm run lint
npm run build
```

**Backend (with MongoDB and Redis running):**
```powershell
cd C:\Users\admin\VOXPOP\backend
go vet ./...
go build ./...
go test -count=1 ./...
```

---

## Production Deployment Preparation

> **Note:** You must supply your own production MongoDB URI, Redis host/credentials, HTTPS domain, and a cryptographically random `JWT_SECRET` (at least 32 characters). Never commit `.env` files or real secrets.

1. **Required Backend Environment Variables (`APP_ENV=production`)**:
   - `APP_ENV=production`
   - `PORT=8080`
   - `MONGODB_URI` — Managed MongoDB connection string (non-localhost)
   - `MONGODB_DATABASE=voxpop`
   - `REDIS_ADDR` — Managed Redis `host:port` (non-localhost)
   - `REDIS_PASSWORD` — Redis auth password
   - `REDIS_DB=0`
   - `JWT_SECRET` — Strong random secret (>= 32 chars)
   - `FRONTEND_URL` — Exact `https://` origin of the deployed frontend (no trailing slash)
2. **Frontend Build Configuration**:
   - Set `VITE_API_BASE_URL=https://<your-api-domain>` and `VITE_WS_BASE_URL=wss://<your-api-domain>` at Vite build time (`npm run build`).
   - Do not expose backend secrets via `VITE_*` variables.
3. **Backend Startup & Containers**:
   - Build and run using `backend/Dockerfile` (multi-stage Alpine build, non-root `voxpop` user, `.env` excluded via `.dockerignore`).
4. **MongoDB & Redis Setup**:
   - Do not expose MongoDB (`27017`) or Redis (`6379`) publicly; restrict access to the backend VPC/network.
   - MongoDB remains the durable source of truth for votes, polls, users, settings, and notifications; Redis counters reconcile from MongoDB on cache miss.
5. **HTTPS, CORS & WebSocket Security**:
   - Serve both frontend and backend over HTTPS (`wss://` for WebSockets).
   - In `APP_ENV=production`, `voxpop_voter` cookie sets `Secure` + `SameSite=None` + `HttpOnly`, CORS allows only `FRONTEND_URL` with `AllowCredentials: true`, and WebSocket `Origin` validation enforces `FRONTEND_URL`.
6. **SPA Routing Fallback**:
   - Serve `frontend/dist` with `try_files $uri $uri/ /index.html;` (included in `frontend/nginx.conf` and `frontend/Dockerfile`) so direct refreshes on `/p/:slug`, `/explore-polls`, `/profile`, and `/settings` resolve cleanly.
7. **Health & Readiness Endpoints**:
   - Configure container/load-balancer liveness probes on `GET /health` and readiness probes on `GET /ready`.
8. **Production Verification Checklist**:
   - Verify `GET /health` returns `200` and `GET /ready` returns `200` (`mongodb: up`, `redis: up`).
   - Verify signup/login, poll creation/publish, `/p/:slug` anonymous voting, duplicate-vote `409`, WebSocket `wss://` live updates, profile, settings, and notification center.
- **Known Limitations**:
  - No `POST /api/polls/:id/close` or `reopen` endpoint yet (disabled in UI).
  - No historical vote timestamps or impression tracking (daily trends and engagement rate are marked unavailable/`N/A` rather than fabricated).
  - Creator analytics fetches up to 20 pages (1,000 polls) and displays a partial-data warning if more polls exist.
  - Creator notifications use 30-second background polling for unread count rather than a dedicated WebSocket push channel, and scheduled poll-expiry reminder jobs are not yet implemented.
