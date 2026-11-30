package filter

import (
	"bufio"
	"log"
	"os"
	"regexp"
	"strings"

	"github.com/importcjj/sensitive"
)

type IFilter interface {
	//定义一个抽象接口,接口是方法签名集合,调用方法时,要使用实例,例如:f.Validate(),只要实例中有这个接口的全部方法,它自动成为这个接口的实例
	Validate(text string) (bool, string)
	FindAll(text string) []string
}

type filter struct {
	//定义一个结构体,持有 sensitive.Filter 指针, 通过实例化该结构体, 就可以使用该实例的方法
	filter *sensitive.Filter
}

func (f *filter) Validate(text string) (bool, string) { //验证内容是否ok, 如果含有敏感词, 则返回false和第一个敏感词
	//将接收者f绑定到filter结构体, f是指向实例的指针, 通过 f 访问结构体内部字段 f.filter,调用底层敏感库方法
	text = " " + strings.Trim(text, " ") + " " //strings.Trim()去掉text首尾空格, 然后前后各加一个空格, 以匹配词库中带空格的词条
	ok, word := f.filter.Validate(text)
	return ok, word
}

func (f *filter) FindAll(text string) []string { //查找内容中的全部敏感词, 以数组返回
	//将接收者f绑定到filter结构体, f是指向实例的指针, 通过 f 访问结构体内部字段 f.filter,调用底层敏感库方法
	text = " " + strings.Trim(text, " ") + " "
	list := f.filter.FindAll(text)
	for i := 0; i < len(list); i++ {
		list[i] = strings.Trim(list[i], " ")
	}
	return list
}

var _filter *filter //单例获取：声明filter, 全局只初始化一次 filter 实例

func GetFilter() IFilter { //单例获取：全局只初始化一次 filter 实例
	return _filter
}

func InitFilter(dictFilePath string) {
	//初始化: 检查词库文件,新建filter实例f,设置噪音字符,加载词库文件,绑定全局唯一实例到f
	if dictFilePath == "" {
		log.Fatal("请指定词库文件")
	}

	_, err := os.Stat(dictFilePath)
	if os.IsNotExist(err) {
		log.Fatal("词库文件不存在,请指定正确词库文件")
	}

	f := sensitive.New()
	f.UpdateNoisePattern("") //过滤噪音字符,此处为无噪音字符
	f.LoadNetWordDict(dictFilePath)
	_filter = &filter{
		filter: f,
	}
}

func OverwriteDict(dictFilePath string) error {
	//格式化字典
	file, err := os.Open(dictFilePath)
	if err != nil {
		log.Fatal(err)
		return err
	}
	re := regexp.MustCompile(`\p{Han}+`)
	newContext := ""
	kwMp := make(map[string]struct{}, 0)
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		line = strings.Trim(line, " ")
		//去重
		if _, ok := kwMp[line]; ok {
			continue
		}
		kwMp[line] = struct{}{}
		match := re.FindString(line)
		if match == "" {
			newContext += " " + line + " \n"
		} else {
			newContext += line + "\n"
		}
	}
	newContext = strings.Trim(newContext, "\n")
	file.Close()
	file, err = os.OpenFile(dictFilePath, os.O_TRUNC|os.O_CREATE|os.O_WRONLY, 0644)
	defer file.Close()
	if err != nil {
		log.Fatal(err)
		return err
	}
	_, err = file.WriteString(newContext)
	if err != nil {
		log.Fatal(err)
		return err
	}
	return err
}
