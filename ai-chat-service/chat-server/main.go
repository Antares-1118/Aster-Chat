package main

import (
	"ai-chat-service/chat-server/data"
	"ai-chat-service/chat-server/server"
	vector_data "ai-chat-service/chat-server/vector-data"
	"ai-chat-service/interceptor"
	"ai-chat-service/pkg/config"
	"ai-chat-service/pkg/db/mysql"
	"ai-chat-service/pkg/db/redis"
	"ai-chat-service/pkg/db/vector"
	"ai-chat-service/pkg/log"
	"ai-chat-service/proto"
	"flag"
	"fmt"
	"net"
	_ "time/tzdata" // Embed timezone data for minimal runtime images.

	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
)

var (
	configFile = flag.String("config", "dev.config.yaml", "")
)

func main() {
	flag.Parse()

	//初始化配置文件
	config.InitConfig(*configFile)
	cnf := config.GetConfig()

	//初始化日志
	log.SetLevel(cnf.Log.Level)
	log.SetOutput(log.GetRotateWriter(cnf.Log.LogPath))
	log.SetPrintCaller(true)

	logger := log.NewLogger()
	logger.SetLevel(cnf.Log.Level)
	log.SetOutput(log.GetRotateWriter(cnf.Log.LogPath))
	log.SetPrintCaller(true)
	//初始化Mysql
	mysql.InitMysql(cnf)
	//初始化Redis
	redis.InitRedisPool(cnf)
	//初始化向量数据库
	vector.InitDB(cnf)

	recordsData := data.NewChatRecordsData(mysql.GetDB())

	lis, err := net.Listen("tcp", fmt.Sprintf("%s:%d", cnf.Server.IP, cnf.Server.Port))
	//创建一个监听器, 监听客户端tcp链接, 监听tcp地址cnf.Server.IP:cnf.Server.Port
	//fmt.Sprintf()返回一个格式化格式化字符串
	if err != nil {
		log.Fatal(err)
	}

	s := grpc.NewServer(grpc.UnaryInterceptor(interceptor.UnaryAuthInterceptor)) //创建 gRPC 服务实例, 用于为HTTP2的DATA建立消息边界, 划分出gRPC消息, 选项是grpc.UnaryInterceptor(一元拦截器,需要开发者定义拦截规则)
	service := server.NewChatService(recordsData, vector_data.NewChatRecordsData(cnf, vector.GetVdb()), cnf, logger)
	proto.RegisterChatServer(s, service)

	healthCheckSry := health.NewServer() //gRPC 官方健康检查服务实例，用于上报服务健康状态
	grpc_health_v1.RegisterHealthServer(s, healthCheckSry)

	if err = s.Serve(lis); err != nil {
		log.Fatal(err)
	}

}
