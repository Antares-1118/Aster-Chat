package main

import (
	"flag"
	"keywords-filter/pkg/config"
	"keywords-filter/pkg/filter"
	"keywords-filter/pkg/log"
)

var (
	configFile = flag.String("config", "dev.config.yaml", "")
	dictFile   = flag.String("dict", "dict.txt", "")
	format     = flag.Bool("format", false, "")
)

func main() {
	flag.Parse()
	if *formatDict {
		//TODO 格式化字典文件
		return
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
}
