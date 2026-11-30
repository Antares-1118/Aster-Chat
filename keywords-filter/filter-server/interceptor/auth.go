package interceptor

import (
	"context"
	"keywords-filter/pkg/config"
	"keywords-filter/pkg/zerror"
	"strings"

	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

func UnaryAuthInterceptor(ctx context.Context, req any, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (resp any, err error) {
	//从grcp上下文中取出metadata, 校验, 并执行被拦截的下一环(业务方法), 在创建新服务时, 此函数作为参数传入
	if info.FullMethod != "/grpc.health.v1.Health/Check" {
		err = oauth2Vaild(ctx)
		if err != nil {
			return nil, err // 鉴权失败，阻断，把错误抛出去
		}
	}
	return handler(ctx, req)
}

func oauth2Vaild(ctx context.Context) error {
	//从 gRPC 入站 ctx 取出 metadata并鉴权
	md, ok := metadata.FromIncomingContext((ctx)) //从 gRPC 入站 ctx 取出 metadata
	if !ok {
		return zerror.NewByMsg("元数据获取失败")
	}
	authorzation := md["authorization"]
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
