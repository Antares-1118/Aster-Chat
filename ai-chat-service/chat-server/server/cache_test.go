package server

import (
	"ai-chat-service/chat-server/data"
	vector "ai-chat-service/chat-server/vector-data"
	"ai-chat-service/pkg/config"
	applog "ai-chat-service/pkg/log"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

type cacheLog struct{ applog.ILogger }

func (cacheLog) Error(...interface{})         {}
func (cacheLog) InfoF(string, ...interface{}) {}

type cacheVectors struct{}

func (cacheVectors) UpsertData(context.Context, []*vector.ChatRecord) error { return nil }
func (cacheVectors) QueryData(context.Context, map[string][]string) ([]vector.SearchHit, error) {
	return []vector.SearchHit{{ID: "1", Score: .98}, {ID: "2", Score: .9}, {ID: "3", Score: .8}}, nil
}

type highSimilarityVectors struct{ cacheVectors }

func (highSimilarityVectors) QueryData(context.Context, map[string][]string) ([]vector.SearchHit, error) {
	return []vector.SearchHit{{ID: "1", Score: .995}}, nil
}

type cacheRecords struct{}

func (cacheRecords) Add(*data.ChatRecord) error { return nil }
func (cacheRecords) GetById(id int64) (*data.ChatRecord, error) {
	return &data.ChatRecord{ID: id, UserMsg: "old", AIMsg: fmt.Sprintf("answer %d", id)}, nil
}

func TestJudgeUnavailableFallsBackToHighSimilarityKeywordMatch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer server.Close()
	cfg := &config.Config{}
	cfg.Judge.URL = server.URL
	s := &chatService{config: cfg, log: cacheLog{}, data: cacheRecords{}, vectorData: highSimilarityVectors{}}
	got := s.findRecord(context.Background(), "new question", []string{"keyword"})
	if got == nil || got.ID != 1 {
		t.Fatalf("expected keyword fallback record 1, got %+v", got)
	}
}

func TestJudgeRejectionDoesNotFallBackToKeywordMatch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, `{"selected_id":null}`)
	}))
	defer server.Close()
	cfg := &config.Config{}
	cfg.Judge.URL = server.URL
	s := &chatService{config: cfg, log: cacheLog{}, data: cacheRecords{}, vectorData: highSimilarityVectors{}}
	if got := s.findRecord(context.Background(), "new question", []string{"keyword"}); got != nil {
		t.Fatalf("expected public-model fallback, got %+v", got)
	}
}
func TestJudgeCacheSelection(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		status     int
		want       int64
	}{
		{"second candidate", `{"selected_id":"2"}`, 200, 2},
		{"third candidate", `{"selected_id":"3"}`, 200, 3},
		{"reject", `{"selected_id":null}`, 200, 0},
		{"unknown", `{"selected_id":"99"}`, 200, 0},
		{"malformed", `not json`, 200, 0},
		{"unavailable", `{}`, 502, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var req struct {
					Question   string `json:"question"`
					Candidates []struct {
						Answer string `json:"answer"`
					} `json:"candidates"`
				}
				if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
					t.Error(err)
				}
				if req.Question != "new question" || len(req.Candidates) != 3 || req.Candidates[1].Answer != "answer 2" {
					t.Errorf("unexpected request: %+v", req)
				}
				w.WriteHeader(tc.status)
				fmt.Fprint(w, tc.body)
			}))
			defer server.Close()
			cfg := &config.Config{}
			cfg.Judge.URL = server.URL
			s := &chatService{config: cfg, log: cacheLog{}, data: cacheRecords{}, vectorData: cacheVectors{}}
			got := s.findRecord(context.Background(), "new question", []string{"keyword"})
			if tc.want == 0 {
				if got != nil {
					t.Fatal("expected model fallback")
				}
			} else if got == nil || got.ID != tc.want {
				t.Fatalf("unexpected record: %+v", got)
			}
		})
	}
}
