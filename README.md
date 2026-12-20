# 🎮 Bulls & Cows PvP (Realtime MVP)

Real-time browser-based PvP game inspired by **Bulls and Cows**, built with **Go + WebSocket** and a lightweight SPA frontend.

The project focuses on **correct game logic, deterministic server-side state, testability, and production-ready infrastructure**, while keeping the MVP simple and extensible.

---

## ✨ Features

- Real-time PvP gameplay via WebSocket
- Server-authoritative game state
- Deterministic Bulls & Cows scoring (with repeated digits)
- Round-based gameplay with optional timer
- Full round history visible to both players
- Automatic reconnect support (client-side)
- CI/CD-ready setup
- Dockerized and PaaS-friendly (Render/Fly/VPS)

---

## 🎯 Game Rules

- Two players participate in a match.
- Each player sets a **4-digit secret number**:
- leading zeros allowed (`0007`)
- repeated digits allowed (`1122`)
- Game proceeds in **rounds**:
- both players submit guesses simultaneously
- if both submit early — the round ends immediately
- if the timer expires and a player did not submit — the guess is marked as **missed**
- After each round, the server calculates:
- **Bulls** — correct digit in correct position
- **Cows** — correct digit in wrong position (multiset-based)
- **Win condition**:
- first player to guess opponent’s secret wins
- if both guess correctly in the same round → **draw**
- Full round history is shared with both players.

All rules and results are enforced **server-side**.

---

## 🏗 Architecture

### Backend
- Go (`net/http`)
- WebSocket for real-time communication
- In-memory state (single instance, MVP scope)
- Clear match lifecycle:
- `waiting_players`
- `waiting_secrets`
- `playing`
- `finished`

### Frontend
- Single-page application (HTML/CSS/JS)
- Same-origin HTTP + WebSocket
- UI is **state-driven** (renders only from server `state`)
- No game logic duplicated on the client

---

## 📁 Project Structure


## Безопасность и локальные проверки

Проверено 2026-10-23: Go 1.26.10 в go.mod, Docker и CI; goose CLI 3.26.0 согласован с модулем. Политика пароля остаётся 1–72 байта по решению пользователя. POST требует `X-Requested-With: XMLHttpRequest`; JSON авторизации — `application/json`. Лимиты авторизации, доверенные прокси (`TRUSTED_PROXY_CIDRS`), ответы 403/415/429 и пример CLI описаны в [api/security.md](api/security.md).

Проверки: `make test`, `make test-race`, `make test-client` (Node.js 22+), `go vet ./...`, `go build ./cmd/server`. CI также запускает govulncheck v1.9.0. Redis integration использует FlushDB и требует отдельного подтверждения; не запускать на рабочих данных. Порты Compose PostgreSQL/Redis привязаны к loopback. Изменения этой задачи не развёрнуты на production.
