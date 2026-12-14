# 关键词服务

先使用 `synonyms.json` 将术语别名统一为标准词，再对未匹配的文本使用 Jieba 0.42.1 精确模式（`cut_all=False, HMM=True`）分词。匹配到的标准词作为完整词语保留。启动时初始化一次，所有请求复用。过滤 `stopwords.txt` 中的停用词、空白和纯标点后，按原顺序去重；没有剩余词时返回空列表。

同义词词典格式为“中文标准词 → 别名列表”，例如：

```json
{"红黑树": ["rbtree", "red-black tree", "black-red tree"]}
```

`FindAll` 输入 `rbtree 和 black-red tree 与红黑树`，返回 `keywords: ["红黑树"]`。英文匹配忽略大小写，短语中的空格可匹配连续空白，同一位置优先匹配最长别名；不替换英文单词内部的子串（如 `myrbtree`）。标准词本身也参与匹配，替换结果不递归替换。未列出的术语仍按原有逻辑分词，不进行自动翻译。词典覆盖常用数据结构、算法、并发、网络、数据库及 AI 术语，可按业务需要扩展；同一别名不能映射到不同标准词。

词典在启动时加载，修改后需要重启服务；Docker 部署需要重新构建镜像并更新服务。历史向量不会自动更新，如需统一新旧检索结果，应使用新规则重新生成历史记录的关键词和向量索引。

停用词采用小型显式列表，可按业务需要编辑。保留“不”“无”“不能”等否定含义，保留数字和单字技术词。停用词过滤与旧 spaCy 内置词表不完全相同。

继续兼容原有 `FindAll` gRPC 接口、Bearer 鉴权和健康检查，Stack 服务名仍为 `keywords`，端口为 50051。查询与索引使用相同结果，敏感词服务不受影响。

在项目根目录构建并部署：

```bash
docker build -t 192.168.175.130:5000/chat/keywords:1.0.0 ./keywords
docker push 192.168.175.130:5000/chat/keywords:1.0.0
docker service update --image 192.168.175.130:5000/chat/keywords:1.0.0 --force ai-chat-stack_keywords
```

首次部署使用 `ai-chat-stack/compose.yaml`。镜像保持统一 Ubuntu 源，无需 spaCy、NumPy 或额外模型下载。旧向量仍由旧分词结果生成，本次替换不会清除或重建已有数据。
