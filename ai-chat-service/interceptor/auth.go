package interceptor

import (
	"ai-chat-service/pkg/config"
	"ai-chat-service/pkg/zerror"
	"context"
	"strings"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

func UnaryAuthInterceptor(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
	if info.FullMethod != "/grpc.health.v1.Health/Check" {
		err := oauth2Vaild(ctx)
		if err != nil {
			return nil, err // 鉴权失败，阻断，把错误抛出去
		}
	}
	return handler(ctx, req)
}

func oauth2Vaild(ctx context.Context) error { //从 gRPC 入站 ctx 取出 metadata并鉴权
	md, ok := metadata.FromIncomingContext((ctx)) //从 gRPC 入站 ctx 取出 metadata
	if !ok {
		return zerror.NewByMsg("元数据获取失败")
	}
	authorzation := md["authorzation"]
	if len(authorzation) < 1 {
		return zerror.NewByMsg("元数据获取失败") //zerror会把错误包装成项目自定义的 ZError
	}

	token := strings.TrimPrefix(authorzation[0], "Bearer ")
	cnf := config.GetConfig()
	if token != cnf.Server.AccessToken {
		return zerror.NewByMsg("鉴权失败")
	}
	return nil
}
