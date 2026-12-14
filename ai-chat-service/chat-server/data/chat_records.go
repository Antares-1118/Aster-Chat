package data

import (
	pb "ai-chat-service/services/db/proto"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"strconv"
	"time"
)

type IChatRecordsData interface {
	Add(record *ChatRecord) error
	GetById(id int64) (*ChatRecord, error)
}

type ChatRecord struct {
	ID              int64    `json:"id"`
	UserMsg         string   `json:"user_msg"`
	UserMsgTokens   int      `json:"user_msg_tokens"`
	UserMsgKeywords []string `json:"user_msg_keywords"`
	AIMsg           string   `json:"ai_msg"`
	AIMsgTokens     int      `json:"ai_msg_tokens"`
	ReqTokens       int      `json:"req_tokens"`
	CreateAt        int64    `json:"create_at"`
}

type chatRecordsData struct{ client pb.KVStoreClient }

func NewChatRecordsData(client pb.KVStoreClient) IChatRecordsData { return &chatRecordsData{client} }
func RecordKey(id int64) string                                   { return "ai_chat:record:" + strconv.FormatInt(id, 10) }

func (d *chatRecordsData) Add(record *ChatRecord) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	// SET 仅支持插入；仅在明确发生 ID 冲突时重新生成 ID，超时且结果不明时不重试。
	for attempt := 0; attempt < 5; attempt++ {
		var raw [8]byte
		if _, err := rand.Read(raw[:]); err != nil {
			return err
		}
		record.ID = int64(binary.BigEndian.Uint64(raw[:]) & ((1 << 63) - 1))
		if record.ID == 0 {
			continue
		}
		value, err := json.Marshal(record)
		if err != nil {
			return err
		}
		_, err = d.client.Set(ctx, &pb.SetRequest{Key: []byte(RecordKey(record.ID)), Value: value})
		if status.Code(err) == codes.AlreadyExists {
			continue
		}
		return err
	}
	return fmt.Errorf("could not allocate a unique record ID")
}

func (d *chatRecordsData) GetById(id int64) (*ChatRecord, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	reply, err := d.client.Get(ctx, &pb.KeyRequest{Key: []byte(RecordKey(id))})
	if err != nil {
		return nil, err
	}
	if !reply.Found {
		return nil, fmt.Errorf("record %d not found", id)
	}
	var record ChatRecord
	if err := json.Unmarshal(reply.Value, &record); err != nil {
		return nil, err
	}
	if record.ID != id {
		return nil, fmt.Errorf("record ID mismatch")
	}
	return &record, nil
}
