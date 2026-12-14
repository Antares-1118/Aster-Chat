package chat_context

import (
	"ai-chat-service/services/db"
	pb "ai-chat-service/services/db/proto"
	"context"
	"encoding/json"
	"fmt"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"time"
)

type kvCache struct{ client pb.KVStoreClient }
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
		return nil, nil
	}
	return &value.ChatMessage, nil
}
func NewKVCache() ContextCache { return &kvCache{db.Client()} }
func (c *kvCache) Get(key string) (*ChatMessage, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	reply, err := c.client.Get(ctx, &pb.KeyRequest{Key: []byte("ai_chat_service_" + key)})
	if err != nil {
		return nil, err
	}
	if !reply.Found {
		return nil, nil
	}
	return decodeCachedMessage(string(reply.Value), time.Now())
}
func (c *kvCache) Set(key string, value *ChatMessage, ttl int) error {
	stored := cachedMessage{ChatMessage: *value}
	if ttl > 0 {
		stored.ExpiresAt = time.Now().Unix() + int64(ttl)
	}
	payload, err := json.Marshal(stored)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req := &pb.SetRequest{Key: []byte("ai_chat_service_" + key), Value: payload}
	_, err = c.client.Set(ctx, req)
	if status.Code(err) != codes.AlreadyExists {
		return err
	}
	// 消息 ID 对应的内容不可变；允许重复写入相同消息，但不重置过期时间。
	existing, readErr := c.client.Get(ctx, &pb.KeyRequest{Key: req.Key})
	if readErr != nil {
		return readErr
	}
	var previous cachedMessage
	if !existing.Found || json.Unmarshal(existing.Value, &previous) != nil {
		return fmt.Errorf("invalid existing context %q", key)
	}
	a, _ := json.Marshal(previous.ChatMessage)
	b, _ := json.Marshal(value)
	if string(a) != string(b) {
		return fmt.Errorf("context ID %q already has different content", key)
	}
	return nil
}
func (c *kvCache) Close() {} // 共享的 gRPC 连接在进程退出时统一关闭。
