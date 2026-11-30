package main

import (
	"flag"
	"fmt"
	"keywords-filter/filter-server/interceptor"
	"keywords-filter/filter-server/server"
	"keywords-filter/pkg/config"
	"keywords-filter/pkg/filter"
	"keywords-filter/pkg/log"
	"keywords-filter/proto"
	"net"

	"google.golang.org/grpc"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
)

var (
	configFile = flag.String("config", "dev.config.yaml", "") //参数名, 默认值, 使用方法
	dictFile   = flag.String("dict", "dict.txt", "")
	formatDict = flag.Bool("format", false, "")
)

func main() {
	flag.Parse() //解析命令行参数
	if *formatDict {
		filter.OverwriteDict(*dictFile)
		return //去重功能命令行输入 --format 去重后直接退出
	}

	//初始化配置文件
	config.InitConfig(*configFile)
	cnf := config.GetConfig()

	//初始化日志
	log.SetLevel(cnf.Log.Level)
	log.SetOutput(log.GetRotateWriter(cnf.Log.LogPath))
	log.SetPrintCaller(true)

	//初始化filter
	filter.InitFilter(*dictFile)

	//创建一个监听器, 监听客户端tcp链接, 监听tcp地址cnf.Server.IP:cnf.Server.Port
	lis, err := net.Listen("tcp", fmt.Sprintf("%s:%d", cnf.Server.IP, cnf.Server.Port))

	//fmt.Sprintf()返回一个格式化格式化字符串
	if err != nil {
		log.Fatal(err)
	}

	//TODO 拦截器,权限校验

	//创建 gRPC 服务实例, 用于为HTTP2的DATA建立消息边界, 划分出gRPC消息, 选项是grpc.UnaryInterceptor(一元拦截器,需要开发者定义拦截规则)
	s := grpc.NewServer(grpc.UnaryInterceptor(interceptor.UnaryAuthInterceptor))
	//实际传入的是 _filter,小写开头,未导出,仅定义时所在包可用,其他包不能直接访问,所以要用GetFilter传出
	service := server.NewFilterService(filter.GetFilter())
	//注册grcp服务
	proto.RegisterFilterServer(s, service)
	//gRPC 官方健康检查服务实例，用于上报服务健康状态
	healthCheckSry := health.NewServer()
	//注册健康检查服务
	grpc_health_v1.RegisterHealthServer(s, healthCheckSry)

	if err = s.Serve(lis); err != nil {
		log.Fatal(err)
	}

}
