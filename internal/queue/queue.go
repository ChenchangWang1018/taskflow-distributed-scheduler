package queue

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
)

type Queue interface {
	Push(context.Context, string) error
	Pop(context.Context) (string, error)
}

type Redis struct {
	client *redis.Client
	name   string
}

func NewRedis(addr, password string, db int, name string) *Redis {
	return &Redis{
		client: redis.NewClient(&redis.Options{Addr: addr, Password: password, DB: db}),
		name:   name,
	}
}

func (r *Redis) Ping(ctx context.Context) error { return r.client.Ping(ctx).Err() }
func (r *Redis) Close() error                   { return r.client.Close() }

func (r *Redis) Push(ctx context.Context, id string) error {
	return r.client.RPush(ctx, r.name, id).Err()
}

func (r *Redis) Pop(ctx context.Context) (string, error) {
	values, err := r.client.BLPop(ctx, 0*time.Second, r.name).Result()
	if err != nil {
		return "", err
	}
	return values[1], nil
}
