package vector_data

import (
	"ai-chat-service/pkg/config"
	pb "ai-chat-service/services/db/proto"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"time"
)

type ChatRecord struct {
	ID  string
	KVs map[string]string
}
type SearchHit struct {
	ID    string
	Score float32
}

type IChatRecordsData interface {
	UpsertData(context.Context, []*ChatRecord) error
	QueryData(context.Context, map[string][]string) ([]SearchHit, error)
}
type chatRecordsData struct {
	config  *config.Config
	http    *http.Client
	client  pb.KVStoreClient
	timeout time.Duration
}

func NewChatRecordsData(c *config.Config, client pb.KVStoreClient) IChatRecordsData {
	timeout := time.Duration(c.VectorDB.Timeout) * time.Second
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &chatRecordsData{config: c, http: &http.Client{Timeout: timeout}, client: client, timeout: timeout}
}
func (d *chatRecordsData) embed(ctx context.Context, text string) ([]float32, error) {
	body, err := json.Marshal(map[string]string{"text": text})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.config.VectorDB.Url+"/embed", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := d.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("embedding HTTP status %d", resp.StatusCode)
	}
	var reply struct {
		Vector []float32 `json:"vector"`
		Model  string    `json:"model"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&reply); err != nil {
		return nil, err
	}
	if reply.Model != d.config.VectorDB.Model {
		return nil, fmt.Errorf("embedding model mismatch")
	}
	if len(reply.Vector) != d.config.VectorDB.Dimension || len(reply.Vector) == 0 {
		return nil, fmt.Errorf("embedding dimension %d, expected %d", len(reply.Vector), d.config.VectorDB.Dimension)
	}
	var norm float64
	for _, x := range reply.Vector {
		if math.IsNaN(float64(x)) || math.IsInf(float64(x), 0) {
			return nil, fmt.Errorf("invalid embedding component")
		}
		norm += float64(x) * float64(x)
	}
	if norm == 0 {
		return nil, fmt.Errorf("zero embedding")
	}
	return reply.Vector, nil
}

// UpsertData 保留原接口名称；kestrel 实际上仅支持插入。
// 已有记录的元数据相同时直接返回，保证重复建索引不会覆盖或删除数据。
func (d *chatRecordsData) UpsertData(ctx context.Context, records []*ChatRecord) error {
	for _, record := range records {
		if err := d.add(ctx, record); err != nil {
			return err
		}
	}
	return nil
}
func (d *chatRecordsData) add(parent context.Context, record *ChatRecord) error {
	ctx, cancel := context.WithTimeout(parent, d.timeout)
	defer cancel()
	id, err := strconv.ParseUint(record.ID, 10, 63)
	if err != nil || id == 0 {
		return fmt.Errorf("invalid vector record ID %q", record.ID)
	}
	text := record.KVs["keywords"]
	if text == "" {
		return fmt.Errorf("empty keywords")
	}
	// 持久化元数据中包含嵌入模型标识，用于检查索引是否匹配。
	payload, _ := json.Marshal(map[string]string{"keywords": text, "embedding": d.config.VectorDB.Model})
	existing, err := d.client.VectorGet(ctx, &pb.VectorIdRequest{Id: id})
	if err != nil {
		return err
	}
	if existing.Found {
		if !bytes.Equal(existing.Value, payload) {
			return fmt.Errorf("vector %d already exists with different metadata", id)
		}
		return nil
	}
	vector, err := d.embed(ctx, text)
	if err != nil {
		return err
	}
	_, err = d.client.VectorAdd(ctx, &pb.VectorAddRequest{Id: id, Value: payload, Vector: vector})
	// 写入失败且执行结果不明时，不自动重试。
	return err
}
func (d *chatRecordsData) QueryData(parent context.Context, text map[string][]string) ([]SearchHit, error) {
	values := text["keywords"]
	if len(values) != 1 || values[0] == "" {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(parent, d.timeout)
	defer cancel()
	vector, err := d.embed(ctx, values[0])
	if err != nil {
		return nil, err
	}
	reply, err := d.client.VectorSearch(ctx, &pb.VectorSearchRequest{Vector: vector, K: 3})
	if err != nil {
		return nil, err
	}
	if len(reply.Hits) == 0 {
		return nil, nil
	}
	hits := make([]SearchHit, 0, 3)
	for _, hit := range reply.Hits {
		if len(hits) == 3 {
			break
		}
		if hit.Id == 0 || hit.Id > math.MaxInt64 || math.IsNaN(float64(hit.Distance)) || math.IsInf(float64(hit.Distance), 0) {
			return nil, fmt.Errorf("invalid vector search result")
		}
		var metadata map[string]string
		if err := json.Unmarshal(hit.Value, &metadata); err != nil || metadata["embedding"] != d.config.VectorDB.Model {
			return nil, fmt.Errorf("vector index embedding model mismatch; rebuild index")
		}
		// kestrel 的 cosine 模式先归一化向量，再返回 1 减去向量点积作为距离。
		score := 1 - hit.Distance
		if score > 1 {
			score = 1
		}
		if score < -1 {
			score = -1
		}
		hits = append(hits, SearchHit{ID: strconv.FormatUint(hit.Id, 10), Score: score})
	}
	return hits, nil
}
