package chat_context

import (
	predis "ai-chat-service/pkg/db/redis"
	"context"
	"encoding/json"
	"time"
	"fmt"
	"github.com/redis/go-redis/v9"
)

type redisCache struct {
	redisClient *redis.Client
}

// 将绝对过期时间保存在值中，兼容仅支持 SET key value 的 KV 服务。
// 嵌入消息结构，保持与已有聊天消息 JSON 的字段布局兼容。
type cachedMessage struct {
	ChatMessage
	ExpiresAt int64 `json:"cache_expires_at,omitempty"`
}

func decodeCachedMessage(str string, now time.Time) (*ChatMessage, error) {
	var value cachedMessage
	if err := json.Unmarshal([]byte(str), &value); err != nil {
		return nil, err
	}
	if value.ExpiresAt > 0 && now.Unix() >= value.ExpiresAt {
		// 过期记录不再用于上下文；底层 KV 中的记录仍然保留。
		return nil, nil
	}
	return &value.ChatMessage, nil
}

func NewRedisCache() ContextCache {
	pool := predis.GetPool()
	return &redisCache{
		redisClient: pool.Get(),
	}
}

func getRedisKey(key string) string {
	return predis.GetKey(key)
}

func (c *redisCache) Get(key string) (*ChatMessage, error) {
	key = getRedisKey(key)
	str, err := c.redisClient.Get(context.Background(), key).Result()
	if err == redis.Nil {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return decodeCachedMessage(str, time.Now())
}

func (c *redisCache) Set(key string, value *ChatMessage, ttl int) error {
	key = getRedisKey(key)
	cached := cachedMessage{ChatMessage: *value}
	if ttl > 0 {
		cached.ExpiresAt = time.Now().Unix() + int64(ttl)
	}
	bytes, err := json.Marshal(cached)
	if err != nil {
		return err
	}
	str := string(bytes)
	// 不发送 EX/PX 参数，由读取逻辑检查值中的过期时间。
	return c.redisClient.Set(context.Background(), key, str, 0).Err()
}

func (c *redisCache) Set_All(key *ChatMessage, value *ChatMessage, ttl int) error {
	cached_key := cachedMessage{ChatMessage: *key}
	cached_value := cachedMessage{ChatMessage: *value}
	if ttl > 0 {
		cached_key.ExpiresAt = time.Now().Unix() + int64(ttl)
		cached_value.ExpiresAt = time.Now().Unix() + int64(ttl)
	}
	bytes_key, err := json.Marshal(cached_key)
	if err != nil {
		return err
	}
	bytes_value, err := json.Marshal(cached_value)
	if err != nil {
		return err
	}
	str_key := string(bytes_key)
	fmt.Printf("Set_All key=%s\n", str_key)
	str_value := string(bytes_value)
	// 不发送 EX/PX 参数，由读取逻辑检查值中的过期时间。
	return c.redisClient.Set(context.Background(), str_key, str_value, 0).Err()
}

func (c *redisCache) Close() {
	pool := predis.GetPool()
	pool.Put(c.redisClient)
}
