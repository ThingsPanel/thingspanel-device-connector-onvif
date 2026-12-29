# ONVIF 发布资料

插件 ID `onvif`、版本 `0.1.0`、投稿分类 `device`，面向安防消防领域的视频安防接入。当前投稿接口仅接受顶层分类，未虚构额外子分类字段。

- `plugin.json`：正式提交内容，使用最终多架构 OCI 固定摘要。
- `receipt.json`：普通投稿者的回执，只保留投稿 ID、版本、状态及公开制品信息。
- `image-verification.json`：匿名拉取验证、索引及各架构 config 摘要、镜像源码版本。
- `catalog-entry-linux-*.json`：与真实 image ID 对齐的安装目录候选；不是正式签名目录，不应绕过 Agent 的可信分发。

插件工具没有独立的服务端 dry-run 接口。预检使用本机 ThingsPanel Publisher MCP 1.5.0 实际导出的 `submit_plugin` 输入 Schema，随后核对公开目录、本人版本回执及正式投稿返回。没有自审。

## 0.1.1 修复版

`0.1.1/` 保存新的镜像核验、安装目录候选与 `plugin-draft-not-submitted.json`。0.1.0 原始投稿清单/回执保持原样；本轮只查回执，未重复投稿、未审批。OCI来源/许可/提交信息由索引注解和构建证明保留，不放在镜像Config.Labels中。

## 0.1.1 正式重新投稿

0.1.0已驳回后，使用原账号以0.1.1重新提交。最终公开资料为 `0.1.1/plugin.json`，新回执 `0.1.1/receipt.json`，状态pending；旧稿驳回读回在prior-rejection.json，原始制品不改。历史草稿和此前“未提交”记录保留作追溯，以本节为准。
