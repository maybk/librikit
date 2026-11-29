# libricore 黄金语料索引

本目录存放完全离线、可重复验证的章节识别黄金样本与快照。

## 语料清单与版权来源

| 文件 | 类型 | 来源与许可 | 覆盖重点 |
| :--- | :--- | :--- | :--- |
| `golden/classic_sanguo.txt` | 中文公版章回节选 | 明·罗贯中《三国演义》（已进入公有领域）精简节选结构 | 章回体（`builtin:cn-hui`）、特殊章与正文“且看下回分解”噪声隔离 |
| `golden/classic_pride.txt` | 英文公版卷章节选 | Jane Austen *Pride and Prejudice*（Project Gutenberg 公有领域文本精简节选，已去除页眉页脚许可声明） | `Volume I` + `Chapter I..V` 罗马数字与英文卷章两层结构 |
| `golden/regression_legacy.txt` | 误判边界回归集 | 项目自编合成文本 | `卷一 第一章` 复合标题、`第三部分`/`第一节课`/`第三集合` 量词歧义、叙述引用、年份与小数噪声 |
