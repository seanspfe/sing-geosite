# sing-geosite (custom fork)

自用的 sing-box geosite 数据库 / rule-set 构建仓库。

上游 `v2fly/domain-list-community` 同步逻辑已在 `main.go` 中注释停用（`/* ... */` 块，保留备查），
现在只读取本仓库 `data/` 目录下自己的清单文件生成产物。

## 产物

| 产物 | 位置 | 用途 |
| --- | --- | --- |
| `geosite.db` | Release 资产 / `release` 分支 | sing-box `geosite` 二进制格式（全部 tag） |
| `geosite-cn.db` | Release 资产 / `release` 分支 | 仅 `geolocation-cn` 一个 tag |
| `geosite-<tag>.srs` | `rule-set` / `rule-set-unstable` 分支 | sing-box `rule_set`，每个 tag 一个 |

## data/ 清单格式

一个文件一个 tag，文件名即 tag 名。语法与上游 `v2fly/domain-list-community` 完全一致：

```
# 注释
example.com                # domain：匹配 example.com 及其所有子域
full:www.example.com       # 只精确匹配
keyword:doubleclick        # 子串匹配
regexp:^ad\d+\.example\.com$  # 正则匹配
include:other-tag          # 并入另一个 tag 的条目
include:other-tag @cn      # 只并入带 @cn 属性的条目
include:other-tag @-cn     # 只并入不带 @cn 属性的条目
example.com @ads           # 打 @ads 属性，会同时生成 <tag>@ads 这个 tag
example.com &AFFILIATION   # 同时把该条目加进 AFFILIATION 这个 tag
```

`data/example` 与 `data/example-extra` 是格式示例（覆盖上面全部语法：domain/full/keyword/regexp/@attr/多属性/& affiliation/include 与 include 属性筛选），只作参照，可随时删除。

`geolocation-cn` 存在时会被合并进 `cn`（并追加 `.cn` 后缀规则）；名称为
`category-*-cn` 的 tag 也会被合并进 `geolocation-cn`。不维护这些也可以，
只是 `geosite-cn.db` / `geosite-cn.srs` 内容会很少。

## 日常使用

1. 在 `data/` 下新增或编辑清单文件（例如 `data/category-ads`、`data/geolocation-cn`）。
2. push 到 `main` → Actions `Release` 自动触发；也可以手动 `workflow_dispatch` 或等每天 UTC 00:00 的 cron。
3. 输入清单的 sha256 与最新 Release tag 后缀一致时跳过构建；否则生成产物、强制推送 `release` / `rule-set` / `rule-set-unstable` 分支并发布 Release（保留最近 10 个）。

## 在 sing-box 中引用

```json
"rule_set": [
  {
    "tag": "cn",
    "type": "remote",
    "format": "binary",
    "url": "https://raw.githubusercontent.com/seanspfe/sing-geosite/rule-set/geosite-cn.srs",
    "update_interval": "1d"
  }
]
```

固定链接：

- 最新资产：`https://github.com/seanspfe/sing-geosite/releases/latest/download/geosite.db`
- 最新资产（cn）：`https://github.com/seanspfe/sing-geosite/releases/latest/download/geosite-cn.db`
- 单个 tag：`https://raw.githubusercontent.com/seanspfe/sing-geosite/rule-set/geosite-<tag>.srs`

## 重新启用上游

`main.go` 中被注释掉的 `githubClient` / `fetch` / `get` / `download` / `release`
（以及 `github` import）取消注释，并把 `main()` 换回 `release("v2fly/domain-list-community", ...)` 即可。
