package cache

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"testing"
	"time"

	"github.com/DmitriyNikulin/gowallet/monolith/internal/idempotency/model"
	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
)

func TestRedisResponse(t *testing.T) {
	server := miniredis.RunT(t)
	cache, err := NewRedis("redis://" + server.Addr())
	if err != nil {
		t.Fatal(err)
	}
	defer cache.Close()
	ctx := t.Context()
	key := model.Key{Operation: "transfer", UserID: uuid.NewString(), Value: uuid.New()}
	hash := sha256.Sum256([]byte("request"))
	response := &model.Response{
		RequestHash: hash[:], TransactionID: uuid.NewString(), StatusCode: 201,
		Body: []byte("{ \"description\": \"a < b\" }\n"), ExpiresAt: time.Now().Add(24 * time.Hour),
	}
	if err := cache.Set(ctx, key, response); err != nil {
		t.Fatal(err)
	}
	server.FastForward(30 * time.Minute)
	got, err := cache.Get(ctx, key)
	if err != nil || got == nil || !bytes.Equal(got.Body, response.Body) || !bytes.Equal(got.RequestHash, hash[:]) {
		t.Fatalf("expected byte-for-byte response, got %+v (%v)", got, err)
	}
	assertMiss := func(k model.Key) {
		t.Helper()
		if got, err := cache.Get(ctx, k); err != nil || got != nil {
			t.Fatalf("expected cache miss, got %+v (%v)", got, err)
		}
	}
	assertMiss(model.Key{UserID: uuid.NewString(), Operation: key.Operation, Value: key.Value})
	assertMiss(model.Key{UserID: key.UserID, Operation: "other", Value: key.Value})
	server.FastForward(30 * time.Minute)
	assertMiss(key)

	// A stale entry must be ignored even if Redis has not evicted it yet.
	response.ExpiresAt = time.Now().Add(-time.Minute)
	if err := cache.Set(ctx, key, response); err != nil || server.Exists(cacheKey(key)) {
		t.Fatalf("expired response should not be cached: %v", err)
	}
	data, err := json.Marshal(response)
	if err != nil {
		t.Fatal(err)
	}
	if err := server.Set(cacheKey(key), string(data)); err != nil {
		t.Fatal(err)
	}
	assertMiss(key)
}
