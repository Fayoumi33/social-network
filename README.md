# Social Network

A Facebook-like social network built with a **React + Vite** frontend and a **Go + SQLite** backend.

## Features

- **Authentication** – registration, login, logout with session cookies
- **Profiles** – public/private visibility, edit profile, followers/following lists
- **Followers** – send follow requests; public profiles auto-accept, private profiles require approval
- **Posts** – create text/image posts with public, almost-private (followers only), or private (selected followers) visibility
- **Comments** – comment on posts with optional images
- **Groups** – create groups, invite users, request to join, group-only posts and comments
- **Events** – create group events with going/not-going responses
- **Notifications** – follow requests, group invitations/requests, event creation
- **Chat** – real-time private and group chat via WebSocket with emoji support

## Tech Stack

- **Frontend:** React 19, React Router DOM, Vite
- **Backend:** Go 1.25, standard `net/http`, Gorilla WebSocket
- **Database:** SQLite with `golang-migrate` migrations
- **Security:** bcrypt password hashing, HttpOnly session cookies
- **Docker:** separate backend and frontend images with `docker-compose`

## Project Structure

```
backend/
  cmd/server/main.go          # Core entry point: DB + hub + router + server
  pkg/
    router/router.go          # Route registration and wiring
    db/sqlite/sqlite.go       # DB connection + migrations
    db/migrations/sqlite/     # SQL migration files
    handlers/                 # HTTP handlers (single-purpose per file)
    middleware/               # session & CORS middleware
    models/                   # Go structs
    websocket/                # WebSocket hub
    utils/                    # helpers (hash, UUID, JSON)
frontend/
  src/
    pages/                    # page components
    components/               # shared components
    context/AuthContext.jsx   # auth state
    api/client.js             # API fetch wrapper
  Dockerfile
  nginx.conf
docker-compose.yml
```

## Running Locally

### Backend only

```bash
cd backend
go run ./cmd/server
```

Server runs on `http://localhost:8080`. Migrations run automatically on startup. SQLite database is stored at `backend/data/socialnetwork.db`.

### Frontend only

```bash
cd frontend
npm install
npm run dev
```

Vite dev server runs on `http://localhost:5173`.

### Full stack with Docker

> Requires Docker Desktop (or Docker Engine) to be running.

```bash
docker-compose up --build
```

- Frontend: `http://localhost:3000`
- Backend API: `http://localhost:8080`

## Environment Variables

### Backend

| Variable | Default | Description |
|----------|---------|-------------|
| `PORT` | `8080` | HTTP server port |
| `DB_PATH` | `data/socialnetwork.db` | SQLite database path |
| `MIGRATIONS_PATH` | `pkg/db/migrations/sqlite` | Migrations directory |

### Frontend

| Variable | Default | Description |
|----------|---------|-------------|
| `VITE_API_URL` | `http://localhost:8080` | Backend API base URL |

## API Highlights

- `POST /api/register`, `POST /api/login`, `POST /api/logout`
- `GET /api/me`
- `GET /api/users/{id}` / followers / following / posts
- `POST /api/users/{id}/follow`, `POST /api/followers/{id}/accept|decline`
- `GET /api/posts`, `POST /api/posts`, `GET/POST /api/posts/{id}/comments`
- `GET /api/groups`, `POST /api/groups`, `GET /api/groups/{id}/posts|events|members`
- `GET /api/notifications`, `POST /api/notifications/{id}/read`
- `GET /api/chats`, `GET /api/chats/{userId}`, `GET /api/chats/group/{groupId}`
- `WS /api/ws`

## Notes

- Uploaded images are saved to `backend/uploads/` and served at `/uploads/{filename}`.
- WebSocket chat enforces that private messages are only delivered when the recipient follows the sender or has a public profile.
