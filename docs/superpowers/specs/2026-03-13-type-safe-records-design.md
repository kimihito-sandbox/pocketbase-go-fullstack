# Type-Safe Record Access with pocketbase-gogen

## 概要

PocketBase のコレクションアクセスに型安全性を導入する。`record.GetString("fieldName")` のような文字列ベースのアクセスを、`pocketbase-gogen` で自動生成した RecordProxy 構造体の型付きメソッドに置き換える。

## 背景

現在のコードは PocketBase の `core.Record` を直接使っており、フィールドアクセスがすべて文字列ベース。フィールド名の typo や型の不一致がコンパイル時に検出されず、実行時エラーになる。

## 方針

- PocketBase 公式の `core.RecordProxy` パターンを採用
- `pocketbase-gogen` でスキーマから RecordProxy コードを自動生成
- 対象コレクション: sessions, categories, todos（users は PocketBase 管理のまま）

## ディレクトリ構成

```
internal/
  models/
    generate.go    # go:generate ディレクティブ
    template.go    # gogen が生成するテンプレート（カスタマイズ可能、コミット対象）
    proxies.go     # gogen が生成する RecordProxy 構造体（コミット対象）
```

## 依存管理

go.mod の `tool` ディレクティブに追加（templ, air と同じパターン）:

```go
tool (
    github.com/a-h/templ/cmd/templ
    github.com/air-verse/air
    github.com/nedieyassin/pocketbase-gogen
)
```

インストール:
```bash
go get -tool github.com/nedieyassin/pocketbase-gogen@latest
```

## 生成ワークフロー

### go generate 統合

```go
// internal/models/generate.go
//go:generate go tool pocketbase-gogen template ../../tmp/pb_data ./template.go
//go:generate go tool pocketbase-gogen generate ./template.go ./proxies.go
```

### justfile

```
gen:
    go generate ./internal/models/
```

### スキーマ変更時のフロー

1. PocketBase のマイグレーションでコレクションを変更
2. `just gen` で再生成
3. コンパイル → 壊れた箇所がエラーで検出される

## ハンドラーの移行

### Before（現在）

```go
records, err := app.FindRecordsByFilter("todos", filter, "-created", 0, 0, params)
for _, record := range records {
    title := record.GetString("title")
    done := record.GetBool("done")
}
```

### After

```go
var todos []*models.Todo
err := app.RecordQuery("todos").
    AndWhere(dbx.NewExp(filter, params)).
    OrderBy("created DESC").
    All(&todos)
for _, todo := range todos {
    title := todo.Title()   // string
    done := todo.Done()     // bool
}
```

## 変更対象ファイル

| ファイル | 変更内容 |
|---|---|
| `go.mod` | pocketbase-gogen を tool に追加 |
| `internal/models/generate.go` | 新規: go:generate ディレクティブ |
| `internal/models/template.go` | 新規: gogen が生成するテンプレート |
| `internal/models/proxies.go` | 新規: gogen が生成する RecordProxy |
| `internal/todo/handler.go` | FindRecordsByFilter → RecordQuery + Todo proxy |
| `internal/category/handler.go` | FindRecordsByFilter → RecordQuery + Category proxy |
| `internal/auth/session.go` | FindFirstRecordByFilter → RecordQuery + Session proxy |
| `templates/` | templ ファイルで *core.Record → proxy 型に変更 |
| `justfile` | gen タスク追加 |

## スコープ外

- users コレクション: PocketBase の認証機能に依存しているため、今回は対象外
- PocketBase のマイグレーションシステム: 既存のまま維持
- フロントエンド: バックエンドのみの変更、テンプレートの出力は変わらない
