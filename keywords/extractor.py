from pathlib import Path
import json
import re
import unicodedata

import jieba


class KeywordExtractor:
    max_length = 1_000_000

    def __init__(self, synonyms_path=None):
        # 启动时初始化一次，所有请求复用默认词典和分词器。
        self.tokenizer = jieba.Tokenizer()
        self.tokenizer.initialize()
        self.stop_words = set(
            Path(__file__).with_name("stopwords.txt").read_text(encoding="utf-8").split()
        )
        # 在分词前匹配完整术语，避免空格、连字符被分词器拆开。
        path = Path(synonyms_path) if synonyms_path is not None else Path(__file__).with_name("synonyms.json")
        dictionary = json.loads(path.read_text(encoding="utf-8"))
        if not isinstance(dictionary, dict):
            raise ValueError("同义词词典必须是中文标准词到别名列表的 JSON 对象")
        self.synonyms = {}
        for canonical, aliases in dictionary.items():
            if not canonical.strip() or not isinstance(aliases, list):
                raise ValueError("同义词标准词不能为空，别名必须是列表")
            for alias in [canonical, *aliases]:
                if not isinstance(alias, str) or not alias.strip():
                    raise ValueError("同义词别名必须是非空字符串")
                key = " ".join(alias.split()).lower()
                if key in self.synonyms and self.synonyms[key] != canonical:
                    raise ValueError(f"同义词别名重复: {alias}")
                self.synonyms[key] = canonical
        patterns = []
        for alias in sorted(self.synonyms, key=len, reverse=True):
            pattern = r"\s+".join(re.escape(part) for part in alias.split(" "))
            # 中文可紧邻术语；英文单词内部不做子串替换。
            if re.match(r"[a-z0-9_]", alias[0]):
                pattern = r"(?<![a-z0-9_])" + pattern
            if re.match(r"[a-z0-9_]", alias[-1]):
                pattern += r"(?![a-z0-9_])"
            patterns.append(pattern)
        self.synonym_pattern = re.compile("|".join(patterns), re.IGNORECASE) if patterns else None

    def tokens(self, text):
        offset = 0
        if self.synonym_pattern is not None:
            for match in self.synonym_pattern.finditer(text):
                yield from self.tokenizer.cut(text[offset:match.start()], cut_all=False, HMM=True)
                yield self.synonyms[" ".join(match.group().split()).lower()]
                offset = match.end()
        yield from self.tokenizer.cut(text[offset:], cut_all=False, HMM=True)

    def extract(self, text):
        # 精确模式保留原词和顺序，过滤停用词、空白、纯标点并去重。
        words = []
        seen = set()
        for token in self.tokens(text):
            word = token.strip()
            if not word or word in self.stop_words:
                continue
            if all(unicodedata.category(char).startswith("P") for char in word):
                continue
            if word not in seen:
                seen.add(word)
                words.append(word)
        return words
