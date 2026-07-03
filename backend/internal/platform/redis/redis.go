// Package redis 提供 go-redis v9 客户端初始化。
//
// 和 db 一样，New 返回 *redis.Client 和 error，不含全局状态。
package redis

import (
	"context"
	"fmt"
	"time"

	goredis "github.com/redis/go-redis/v9"
)

// Config 是 Redis 连接的必填参数。
type Config struct {
	URL string
}

// New 返回已 ping 成功的 *redis.Client。
func New(cfg Config) (*goredis.Client, error) {
	opts, err := goredis.ParseURL(cfg.URL)
	if err != nil {
		return nil, fmt.Errorf("redis parse url: %w", err)
	}
	rdb := goredis.NewClient(opts)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := rdb.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("redis ping: %w", err)
	}
	return rdb, nil
}