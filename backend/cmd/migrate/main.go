// Package main 提供 Hify 数据库迁移 CLI。
//
// 行为遵循 .claude/directory-standard.md §3，仅放置入口；
// 实际迁移文件位于 backend/migrations/。
//
// 用法：
//
//	migrate up                           # 应用全部未执行迁移
//	migrate down [steps]                 # 回退迁移，steps 默认 1
//	migrate status                       # 输出当前版本
//
// 连接串来自环境变量 DATABASE_URL，与 deployments/.env.example 一致。
package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"strconv"

	"github.com/golang-migrate/migrate/v4"
	_ "github.com/golang-migrate/migrate/v4/database/postgres"
	_ "github.com/golang-migrate/migrate/v4/source/file"
)

const migrationsPath = "file://migrations"

func main() {
	if len(os.Args) < 2 {
		usageAndExit()
	}

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		log.Fatal("migrate: DATABASE_URL is required")
	}

	m, err := migrate.New(migrationsPath, dsn)
	if err != nil {
		log.Fatalf("migrate: init: %v", err)
	}
	defer func() {
		if srcErr, dbErr := m.Close(); srcErr != nil || dbErr != nil {
			log.Printf("migrate: close: src=%v db=%v", srcErr, dbErr)
		}
	}()

	switch os.Args[1] {
	case "up":
		err = m.Up()
	case "down":
		steps := 1
		if len(os.Args) >= 3 {
			n, parseErr := strconv.Atoi(os.Args[2])
			if parseErr != nil || n <= 0 {
				log.Fatalf("migrate: down steps must be positive int")
			}
			steps = n
		}
		err = m.Steps(-steps)
	case "status":
		version, dirty, vErr := m.Version()
		if errors.Is(vErr, migrate.ErrNilVersion) {
			fmt.Println("migrate: no migrations applied yet")
			return
		}
		if vErr != nil {
			log.Fatalf("migrate: status: %v", vErr)
		}
		state := "clean"
		if dirty {
			state = "dirty"
		}
		fmt.Printf("migrate: version=%d state=%s\n", version, state)
		return
	default:
		usageAndExit()
	}

	if err != nil && !errors.Is(err, migrate.ErrNoChange) {
		log.Fatalf("migrate: %v", err)
	}
	fmt.Println("migrate: ok")
}

func usageAndExit() {
	fmt.Fprintln(os.Stderr, "usage: migrate <up|down [steps]|status>")
	os.Exit(2)
}
