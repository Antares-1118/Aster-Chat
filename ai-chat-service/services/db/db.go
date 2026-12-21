// db 包管理可供并发调用的共享 kestrel gRPC 连接。
package db

import (
	pb "ai-chat-service/services/db/proto"
	"fmt"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

var client pb.KVStoreClient

func Init(address string) (*grpc.ClientConn, error) {
	if address == "" {
		return nil, fmt.Errorf("dependOn.db.address is required")
	}
	conn, err := grpc.NewClient(address, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return nil, err
	}
	client = pb.NewKVStoreClient(conn)
	return conn, nil
}

func Client() pb.KVStoreClient { return client }
