package vector_data

import (
	"ai-chat-service/pkg/config"
	pb "ai-chat-service/services/db/proto"
	"context"
	"fmt"
	"google.golang.org/grpc"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type searchClient struct {
	pb.KVStoreClient
	t *testing.T
}

func (c searchClient) VectorSearch(_ context.Context, r *pb.VectorSearchRequest, _ ...grpc.CallOption) (*pb.VectorSearchReply, error) {
	if r.K != 3 {
		c.t.Errorf("K=%d, expected 3", r.K)
	}
	return &pb.VectorSearchReply{Hits: []*pb.VectorHit{
		{Id: 1, Distance: .01, Value: []byte(`{"embedding":"test"}`)},
		{Id: 2, Distance: .1, Value: []byte(`{"embedding":"test"}`)},
		{Id: 3, Distance: .2, Value: []byte(`{"embedding":"test"}`)},
	}}, nil
}
func TestQueryTopThree(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, `{"vector":[1,0],"model":"test"}`) }))
	defer server.Close()
	c := &config.Config{}
	c.VectorDB.Model = "test"
	c.VectorDB.Dimension = 2
	c.VectorDB.Url = server.URL
	d := &chatRecordsData{config: c, http: server.Client(), client: searchClient{t: t}, timeout: time.Second}
	hits, err := d.QueryData(context.Background(), map[string][]string{"keywords": {"question"}})
	if err != nil || len(hits) != 3 {
		t.Fatalf("hits=%v err=%v", hits, err)
	}
	if hits[0].ID != "1" || hits[1].ID != "2" || hits[2].ID != "3" {
		t.Fatalf("unexpected order: %v", hits)
	}
}
