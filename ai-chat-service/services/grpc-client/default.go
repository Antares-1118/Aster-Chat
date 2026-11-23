package grpc_client

import (
	"ai-chat-service/pkg/log"

	"google.golang.org/grpc"
)

type ServiceClient interface {
	GetPool(addr string) ClientPool
}

type DefaultClient struct {
}

func (c *DefaultClient) GetPool(addr string) ClientPool {
	pool, err := NewPool(addr, c.getOptions()...)
	if err != nil {
		log.Error(err)
	}
	return pool
}

func (c *DefaultClient) getOptions() []grpc.DialOption {
	opts := make([]grpc.DialOption, 0)
	return opts
}
