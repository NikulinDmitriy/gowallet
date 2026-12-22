package cache

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"time"

	"github.com/DmitriyNikulin/gowallet/monolith/internal/idempotency/model"
	"github.com/redis/go-redis/v9"
)

type Redis struct {
	client *redis.Client
}

func NewRedis(url string) (*Redis, error) {
	opts, err := redis.ParseURL(url)
	if err != nil {
		return nil, err
	}
	// A cache outage should consume only a small part of the transfer deadline.
	opts.MaxRetries = -1
	opts.DialerRetries = 1
	opts.DialTimeout = 100 * time.Millisecond
	opts.ContextTimeoutEnabled = true
	return &Redis{client: redis.NewClient(opts)}, nil
}

func (r *Redis) Close() error {
	return r.client.Close()
}

func cacheKey(key model.Key) string {
	return "idempotency:v1:" + key.Operation + ":" + key.UserID + ":" + key.Value.String()
}

func (r *Redis) Get(ctx context.Context, key model.Key) (*model.Response, error) {
	data, err := r.client.Get(ctx, cacheKey(key)).Bytes()
	if errors.Is(err, redis.Nil) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var response model.Response
	if err := json.Unmarshal(data, &response); err != nil {
		return nil, err
	}
	if !response.ExpiresAt.After(time.Now()) {
		return nil, nil
	}
	if len(response.RequestHash) != sha256.Size || response.TransactionID == "" ||
		response.StatusCode < 200 || response.StatusCode >= 300 || !json.Valid(response.Body) {
		return nil, errors.New("invalid cached idempotency response")
	}
	return &response, nil
}

func (r *Redis) Set(ctx context.Context, key model.Key, response *model.Response) error {
	data, err := json.Marshal(response)
	if err != nil {
		return err
	}
	ttl := min(time.Hour, time.Until(response.ExpiresAt))
	if ttl < time.Millisecond {
		return nil
	}
	return r.client.Set(ctx, cacheKey(key), data, ttl).Err()
}
