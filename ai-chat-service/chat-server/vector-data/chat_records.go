package vector_data

import (
	"ai-chat-service/pkg/config"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

const CHAT_RECORDS = "chat_records"

type ChatRecord struct {
	text string
}
type IChatRecordsData interface {
	UpsertData(ctx context.Context, text string) error
	QueryData(ctx context.Context, text string) (db_text string, score float32, err error)
}

type chatRecordsData struct {
	config *config.Config
	client *http.Client
}

func NewChatRecordsData(config *config.Config) IChatRecordsData {
	return &chatRecordsData{
		config: config,
		client: &http.Client{Timeout: 30 * time.Second},
	}
}

func (d *chatRecordsData) post(ctx context.Context, path, text string, result any) error {
	body, err := json.Marshal(map[string]string{"key": text})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(
		ctx, http.MethodPost, d.config.VectorDB.Url+path, bytes.NewReader(body),
	)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := d.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("vecdb HTTP 状态码: %d", resp.StatusCode)
	}
	if result != nil {
		return json.NewDecoder(resp.Body).Decode(result)
	}
	return nil
}

func (d *chatRecordsData) UpsertData(ctx context.Context, text string) error {
	return d.post(ctx, "/embed", text, nil)
}
func (d *chatRecordsData) QueryData(ctx context.Context, text string) (string, float32, error) {
	var result struct {
		Documents          [][]string   `json:"documents"`
		CosineSimilarities [][]*float32 `json:"cosine_similarities"`
	}
	if err := d.post(ctx, "/search", text, &result); err != nil {
		return "", 0, err
	}
	if len(result.Documents) == 0 || len(result.Documents[0]) == 0 {
		return "", 0, nil
	}

	var score float32
	if len(result.CosineSimilarities) > 0 &&
		len(result.CosineSimilarities[0]) > 0 &&
		result.CosineSimilarities[0][0] != nil {
		score = *result.CosineSimilarities[0][0]
	}
	return result.Documents[0][0], score, nil
}
