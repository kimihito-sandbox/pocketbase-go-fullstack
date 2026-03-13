package main

import (
	"fmt"
	"log"

	"github.com/pocketbase/pocketbase"
	"github.com/pocketbase/pocketbase/core"

	_ "github.com/kimihito-sandbox/pocketbase-go-fullstack/migrations"
)

func main() {
	app := pocketbase.New()

	if err := app.Bootstrap(); err != nil {
		log.Fatal(err)
	}

	// Create demo user
	users, _ := app.FindCollectionByNameOrId("users")
	user := core.NewRecord(users)
	user.SetEmail("demo@example.com")
	user.SetPassword("password1234")
	user.Set("name", "デモユーザー")
	if err := app.Save(user); err != nil {
		log.Fatal("failed to create user:", err)
	}
	fmt.Println("Created user: demo@example.com / password1234")

	// Create categories
	cats, _ := app.FindCollectionByNameOrId("categories")
	categoryNames := []struct {
		name  string
		color string
	}{
		{"仕事", "blue"},
		{"個人", "green"},
		{"買い物", "orange"},
	}

	var categoryIds []string
	for i, c := range categoryNames {
		record := core.NewRecord(cats)
		record.Set("user", user.Id)
		record.Set("name", c.name)
		record.Set("color", c.color)
		record.Set("position", i)
		if err := app.Save(record); err != nil {
			log.Fatal("failed to create category:", err)
		}
		categoryIds = append(categoryIds, record.Id)
		fmt.Printf("Created category: %s\n", c.name)
	}

	// Create sample todos
	todos, _ := app.FindCollectionByNameOrId("todos")
	todoData := []struct {
		title    string
		priority string
		done     bool
		category int // index into categoryIds
	}{
		{"プロジェクト企画書を作成", "high", false, 0},
		{"牛乳を買う", "low", true, 2},
		{"ジムに行く", "medium", false, 1},
		{"週次レポートを提出", "high", false, 0},
	}

	for i, td := range todoData {
		record := core.NewRecord(todos)
		record.Set("user", user.Id)
		record.Set("title", td.title)
		record.Set("priority", td.priority)
		record.Set("done", td.done)
		record.Set("category", categoryIds[td.category])
		record.Set("position", i)
		if err := app.Save(record); err != nil {
			log.Fatal("failed to create todo:", err)
		}
		fmt.Printf("Created todo: %s\n", td.title)
	}

	fmt.Println("\nSeed complete!")
}
