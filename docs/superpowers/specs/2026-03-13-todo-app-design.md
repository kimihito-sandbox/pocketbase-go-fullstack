# ToDo App Design Spec

PocketBase + Templ + olivere/vite + pnpm を使った、プロダクション指向のToDoアプリ。

## Tech Stack

| 技術 | 用途 |
|------|------|
| PocketBase v0.23+ (embedded) | バックエンド / DB (SQLite) / 認証基盤 |
| Templ | サーバーサイドHTMLテンプレート |
| olivere/vite (Helper Function) | Viteアセット統合 |
| htmx | フロントエンドインタラクション (フル活用) |
| DaisyUI (Tailwind CSS) | UIコンポーネント / スタイリング |
| pnpm | フロントエンドパッケージ管理 |
| Air | Goホットリロード |
| just | タスクランナー |

## Project Structure

```
pocketbase-go-fullstack/
├── main.go                  # エントリポイント: PocketBase初期化 + カスタムルート登録
├── go.mod / go.sum
├── justfile                 # タスクランナー (dev, build, migrate等)
├── .air.toml                # Air設定 (Go + Templのホットリロード)
├── internal/
│   ├── auth/
│   │   ├── session.go       # セッション管理 (CRUD, クリーンアップ)
│   │   ├── middleware.go     # 認証ミドルウェア (Cookie→セッション→ユーザー解決)
│   │   └── handlers.go      # ログイン/登録/ログアウトのハンドラ
│   ├── todo/
│   │   └── handlers.go      # ToDo CRUD ハンドラ
│   └── shared/
│       └── context.go       # リクエストコンテキストにユーザー情報を格納するヘルパー
├── templates/
│   ├── layouts/
│   │   └── base.templ       # 共通レイアウト (head, nav, htmx/DaisyUI読み込み)
│   ├── auth/
│   │   ├── login.templ
│   │   └── register.templ
│   ├── todo/
│   │   ├── list.templ       # ToDo一覧ページ (フルページ)
│   │   ├── item.templ       # ToDo単体 (htmxパーシャル)
│   │   ├── form.templ       # 作成/編集フォーム (htmxパーシャル)
│   │   └── filter.templ     # フィルタ/ソートUI
│   └── components/
│       └── toast.templ      # 通知コンポーネント
├── frontend/
│   ├── package.json
│   ├── pnpm-lock.yaml
│   ├── vite.config.ts
│   ├── tailwind.config.ts
│   ├── src/
│   │   ├── main.ts          # Viteエントリポイント (htmx等のインポート)
│   │   └── css/
│   │       └── app.css      # Tailwind directives + カスタムCSS
│   └── dist/                # ビルド出力 (本番時embed)
├── migrations/              # PocketBaseマイグレーション
└── pb_data/                 # PocketBaseデータ (gitignore)
```

## Data Model

### users (PocketBase built-in auth collection)

| Field | Type | Notes |
|-------|------|-------|
| id | string | PocketBase auto-generated (15 chars) |
| email | string | Built-in |
| password | string | Built-in (hashed) |
| name | string | Display name |
| created/updated | datetime | Built-in |

### sessions (custom collection)

| Field | Type | Notes |
|-------|------|-------|
| id | string | Auto-generated (internal use only) |
| token | string | Cryptographically random token (`crypto/rand`, 32 bytes, base64url). Used as cookie value |
| user | relation (users) | Owner |
| expiresAt | datetime | Expiration time |
| created | datetime | Built-in |

### categories (custom collection)

| Field | Type | Notes |
|-------|------|-------|
| id | string | Auto-generated |
| user | relation (users) | Owner |
| name | string | Category name |
| color | string | DaisyUI badge color (e.g. "primary", "accent") |
| position | number | Sort order |
| created/updated | datetime | Built-in |

### todos (custom collection)

| Field | Type | Notes |
|-------|------|-------|
| id | string | Auto-generated |
| user | relation (users) | Owner |
| title | string | Task name (required) |
| description | string | Detail memo (optional) |
| done | bool | Completion flag |
| priority | select | "low" / "medium" / "high" |
| dueDate | datetime | Due date (optional) |
| category | relation (categories) | Category (optional) |
| position | number | Sort order (auto-assigned on creation as max+1, not manually reorderable in v1) |
| created/updated | datetime | Built-in |

Note: `position` on both todos and categories is reserved for future drag-and-drop reordering. In v1, items are sorted by priority/dueDate/created. The field exists to avoid a schema migration later.

### API Rules

All collections enforce user-scoped access:

```
List/View:   user = @request.auth.id
Create:      user = @request.auth.id
Update:      user = @request.auth.id
Delete:      user = @request.auth.id
```

In practice, data access goes through custom Go routes using PocketBase's internal API, so these rules serve as a safety net.

## Routing

### Route Table

| Method | Path | Type | Description |
|--------|------|------|-------------|
| GET | `/` | redirect | → `/todos` or `/login` |
| GET | `/login` | full page | Login form |
| POST | `/login` | htmx | Authenticate → create session |
| GET | `/register` | full page | Registration form |
| POST | `/register` | htmx | Create user → auto-login |
| POST | `/logout` | htmx | Delete session → redirect |
| GET | `/todos` | full page | ToDo list (with filters/sort) |
| POST | `/todos` | htmx | Create todo → prepend to list |
| GET | `/todos/{id}/edit` | htmx | Return edit form partial |
| PUT | `/todos/{id}` | htmx | Update todo → re-render item |
| PATCH | `/todos/{id}/toggle` | htmx | Toggle done → re-render item |
| DELETE | `/todos/{id}` | htmx | Delete todo → remove from list |
| GET | `/todos/{id}` | htmx | Return single item partial (for edit cancel) |
| GET | `/todos/filter` | htmx | Filter/sort change → re-render list |
| GET | `/categories` | htmx | Category list (for select) |
| POST | `/categories` | htmx | Create category |
| DELETE | `/categories/{id}` | htmx | Delete category |

### Middleware

```
All routes
 └─ Session resolution middleware (Cookie → session → user in context)
     ├─ /login, /register  → redirect to /todos if authenticated
     └─ /todos/*, /categories/* → redirect to /login if unauthenticated
```

## htmx Interaction Patterns

### Pattern 1: Create Todo (prepend to list)

```
hx-post="/todos"
hx-target="#todo-list"
hx-swap="afterbegin"
→ Server returns item.templ + HX-Trigger: {"formReset":"","showToast":{"message":"作成しました"}}
  Client-side: document.addEventListener("formReset", (e) => e.detail.elt.closest("form").reset())
```

### Pattern 2: Toggle Done (inline update)

```
hx-patch="/todos/{id}/toggle"
hx-target="closest .todo-item"
hx-swap="outerHTML"
→ Server returns updated item.templ
```

### Pattern 3: Inline Edit

```
[Edit button]
hx-get="/todos/{id}/edit"
hx-target="closest .todo-item"
hx-swap="outerHTML"
→ Replaces item with edit form

[Save]
hx-put="/todos/{id}"
hx-target="closest .todo-item"
hx-swap="outerHTML"
→ Replaces form with updated item

[Cancel]
hx-get="/todos/{id}"
hx-target="closest .todo-item"
hx-swap="outerHTML"
→ Re-fetches read-only item, discarding edit form
```

### Pattern 4: Delete (remove from list)

```
hx-delete="/todos/{id}"
hx-target="closest .todo-item"
hx-swap="delete"
hx-confirm="本当に削除しますか？"
→ Server returns 200 with empty body. hx-swap="delete" removes the target element.
```

### Pattern 5: Filter/Sort

```
hx-get="/todos/filter"
hx-target="#todo-list"
hx-swap="innerHTML"
hx-include="[name='category'],[name='sort'],[name='done']"
→ Server returns filtered list
```

### Pattern 6: Category Management

Categories are managed inline on the ToDo list page via a dropdown/modal triggered from the filter area.

```
[Add category button in filter area]
hx-get="/categories"
hx-target="#category-manager"
hx-swap="innerHTML"
→ Opens category list with inline create/delete

[Create category]
hx-post="/categories"
hx-target="#category-manager"
hx-swap="innerHTML"
→ Returns updated category list

[Delete category]
hx-delete="/categories/{id}"
hx-target="closest .category-item"
hx-swap="delete"
hx-confirm="カテゴリを削除しますか？関連するToDoのカテゴリは解除されます。"
```

### Toast Notifications

Server sets `HX-Trigger: showToast` response header. Client-side htmx event listener displays DaisyUI toast for success/error feedback.

### Error Handling

- **Validation errors (422)**: Server returns partial HTML with error messages per field. htmx swaps them into the form. Configure `htmx.config.responseHandling` to swap on 422.
- **Server errors (500)**: Global `htmx:responseError` event listener displays an error toast via DaisyUI.
- **Network errors**: `htmx:sendError` event listener displays a "connection lost" toast.

## Authentication Flow (Server-Side Sessions)

### Session Lifecycle

```
[Register/Login]
  ① Authenticate via PocketBase internal API
     app.FindAuthRecordByEmail() → record.ValidatePassword()
  ② Create session record
     Insert {user, expiresAt: now+24h} into sessions collection
  ③ Set cookie
     Set-Cookie: session_id=<token>; HttpOnly; Secure; SameSite=Lax; Path=/; Max-Age=86400

[Per-request]
  ① Middleware reads session_id (token) from Cookie
  ② Look up session record by token + check expiration
  ③ Valid → expand user, store in request context
  ④ Invalid/expired → delete cookie → redirect to /login

[Active extension (sliding window)]
  If remaining session time < 12h, extend expiresAt by +24h AND refresh cookie Max-Age
  (Minimizes DB writes while keeping active users logged in)

[Logout]
  ① Delete session record
  ② Delete cookie (Max-Age=0)
  ③ Redirect to /login

[Cleanup]
  PocketBase OnCron: delete expired sessions every hour
```

### SessionManager Interface

```go
type SessionManager struct {
    app core.App
}

CreateSession(userId string) (token string, err error)
ValidateSession(token string) (user *core.Record, err error)
ExtendSession(token string) error
DeleteSession(token string) error
DeleteUserSessions(userId string) error   // Invalidate all sessions on password change
CleanupExpired() error                    // For cron
```

### Security Measures

| Measure | Implementation |
|---------|---------------|
| Session fixation | New cryptographically random token on every login |
| CSRF | SameSite=Lax cookie prevents cross-origin form submission. For defense-in-depth, all state-changing htmx requests include a CSRF token via `hx-headers` set from a `<meta>` tag. Server middleware validates the token on POST/PUT/PATCH/DELETE. Token is generated per-session and stored in the session record |
| Cookie attributes | HttpOnly, Secure, SameSite=Lax |
| Brute force | PocketBase built-in rate limiting + login attempt limiting |
| Password change | `DeleteUserSessions(userId)` invalidates all sessions → force re-login |

### Auth htmx Flows

Login: `hx-post="/login"` → success: HX-Redirect to /todos, failure: error message in `#login-error`.

Register: `hx-post="/register"` → success: auto-login + HX-Redirect to /todos, failure: validation errors per field.

## Build and Deploy

### Development Mode

```
just dev
  ├── templ generate --watch          # .templ → .go (file watcher)
  ├── air                             # Go rebuild + restart (localhost:8090)
  └── pnpm --prefix frontend dev      # Vite dev server (localhost:5173)
```

- olivere/vite `IsDev: true` makes Templ layouts reference Vite dev server assets
- Air watches `**/*_templ.go` changes (excludes `.templ` source to avoid infinite loop)
- PocketBase Admin UI available at `localhost:8090/_/`

### Production Build

```
just build
  ① templ generate
  ② cd frontend && pnpm build         # → frontend/dist/
  ③ go build -o server ./main.go      # embed.FS bundles dist → single binary
```

```go
//go:embed all:frontend/dist
var distFS embed.FS
```

Single binary output. Binary + pb_data directory is all that's needed to run.

### Dev/Prod Toggle

```go
isDev := flag.Bool("dev", false, "enable development mode")
```

- `./server --dev` → Vite dev server, verbose logs
- `./server` → embedded assets, production log level

### justfile Commands

| Command | Description |
|---------|-------------|
| `just dev` | Start Air + Vite dev + templ watch in parallel |
| `just build` | templ generate → Vite build → go build |
| `just migrate` | Run PocketBase migrations |
| `just seed` | Insert sample data for development |
| `just clean` | Clean pb_data, dist, generated files |

### .gitignore

```
pb_data/
frontend/dist/
frontend/node_modules/
*_templ.go
tmp/
```

## Testing Strategy (TDD)

Development follows the Red-Green-Refactor cycle: write a failing test first, implement the minimum code to pass, then refactor.

| Layer | Target | Approach |
|-------|--------|----------|
| Session management | SessionManager methods | Unit tests with PocketBase test app instance |
| Handlers | Request/response for each route | `httptest` + PocketBase test instance. Verify htmx headers and partial HTML |
| Middleware | Auth guard, CSRF | Test authenticated/unauthenticated/expired cases |
| Integration | Auth → create todo → complete → delete flow | End-to-end with PocketBase test instance |

PocketBase provides `tests.NewTestApp()` for creating isolated test instances with real SQLite databases, enabling realistic tests without mocks.
