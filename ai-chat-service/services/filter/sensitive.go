package keywords_filter

import (
	"ai-chat-service/pkg/config"
	grpc_client "ai-chat-service/services/grpc-client"
	"sync"
)

var senstivePool grpc_client.ClientPool
var senstiveOnce sync.Once

type senstiveClient struct {
	grpc_client.DefaultClient
}

func GetSenstiveClientPool() grpc_client.ClientPool {
	senstiveOnce.Do(func() {
		cnf := config.GetConfig()
		c := &senstiveClient{}
		senstivePool = c.GetPool(cnf.DependOn.Sensitive.Address)
	})
	return senstivePool
}
