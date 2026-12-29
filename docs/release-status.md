# 0.1.1 重新投稿回执

旧稿0.1.0已读回rejected；按用户授权，原投稿账号提交0.1.1，正式站已读回pending。新回执ID `2effa656-38d8-4a2a-a907-7be4036f77fb`，device，amd64/arm64，镜像摘要94c0116f7d26e5cac76029087586f3c077cb78b9865b3970e602b79c4f33fbdb。未自行审批、未覆盖旧制品。

公开资料使用 https://r.thingspanel.cn/guides/onvif-0.1.1.html ，HTTP200，介绍/更新说明/FAQ仅保留功能及实际使用条件。镜像匿名哈希/源码/架构/空Config.Labels、许可证原文和官方输入Schema均已重新核对。详见publication/0.1.1的plugin.json、receipt.json、prior-rejection.json及resubmission-preflight.json。

以下为历史发布和验收记录，旧状态以本节最新回执为准。

---

# 0.1.1 修复版补充

0.1.1 已发布镜像，源码 `17247c40320b77324d0e0e96fa1b9ce03e4904e9`，固定摘要 `sha256:94c0116f7d26e5cac76029087586f3c077cb78b9865b3970e602b79c4f33fbdb`。双架构与匿名摘要/OCI索引注解已验证，Config.Labels为空；CI52419673964全绿。修复订阅引用参数命名空间和恢复时错误标志。

本轮真实平台绑定和遥测入库已补齐，细节见[补验收](real-platform-followup.md)。完整告警状态/离线恢复/平台重启读回仍受既有平台Lua解码崩溃阻塞，未计为通过。独立本地测试签名的完整生命周期已通过：prepare/grant/activate、健康、Agent重启读回、revoke/retire及实际移除；首超时和幂等重试均保留，见[签名安装验收](signed-install-acceptance.md)。不是正式签名目录分发或完整真实平台业务验收。

0.1.0 原投稿 `3bd0908a-5688-437d-b57f-1c5e2bd29068` 仍pending；0.1.1未重复投稿、不自审，投稿草稿单独放在 `publication/0.1.1/`。0.1.0真实告警解析已发现缺陷，应采用0.1.1修复版，不将旧模拟结果冒充真实告警通过。以下保留原发布记录以便追溯。

---

# ONVIF 0.1.0 发布状态

- 插件 ID：`onvif`，分类：`device`（安防消防领域的视频安防接入）。
- 仓库：https://github.com/ThingsPanel/thingspanel-device-connector-onvif ，独立源码 MIT；第三方许可及 SDK 官方回溯授权声明随附。
- 镜像源码：`3d78ccc5622b0435e94c9b13f53287081a78063c`。
- 固定镜像：`ghcr.io/thingspanel/thingspanel-device-connector-onvif@sha256:1fa7b664c499c7eb1f05fd2dfd31250409697b3fb60a902201b4ec55227a6bcd`。
- [最终构建 52414603865](https://github.com/ThingsPanel/thingspanel-device-connector-onvif/actions/runs/52414603865) 成功，amd64/arm64 双架构 OCI 索引、平台 manifest/config 摘要及源码 revision 已匿名读取核对；具体记录见 [image-verification.json](../publication/image-verification.json)。
- Go race/vet、三种模拟品牌风格、回环UDP发现、ONVIF订阅生命周期及RTSP鉴权/断线恢复通过；模拟平台+实际插件+独立原生MQTT读回通过。
- go2rtc 真实媒体输出前后各35帧、各成功解码10帧；鉴权拒绝、断流及恢复通过；插件对该真实路由的未缓存 DESCRIBE/映射测试通过。
- Linux amd64 runner 上的实际镜像已通过非root、只读根、cap-drop ALL、健康/表单/重启检查。arm64已构建，未单独运行验收。
- 发布字段已用正式 Publisher MCP 1.5.0 的实际输入 Schema 预检，镜像与提交清单摘要固定。资源中心投稿已接受且官方MCP读回一致：ID `3bd0908a-5688-437d-b57f-1c5e2bd29068`，`onvif@0.1.0`，`device`，状态 `pending`。仅待审核，未自审、未声称上架；[回执](../publication/receipt.json)。

## 验收边界与后续

1. **真实 ThingsPanel 平台绑定和遥测入库未完成**：本机独立平台容器创建后未启动成功，随后 Docker daemon 无法连接。没有重启或修改共享服务。实际MQTT读回的上游为HTTP模拟平台，不能替代真实平台验收。
2. **真实摄像头、物理移动告警和物理局域网发现未实测**，模拟结果不代表品牌型号兼容性认证。
3. Media2、IPv6发现、跨主机服务地址及厂商私有告警不在本版能力内；纯RTSP不提供移动告警。
4. `publication/catalog-entry-linux-*.json` 与真实image ID对齐，但仅为安装目录候选。未修改/签发共享正式安装目录，正式可信分发需维护方处理。

原始模拟/媒体测试数据保留在Git忽略目录，公开记录与制品不含真实设备凭据。详细证据见[协议](protocol-acceptance.md)、[媒体](media-acceptance.md)、[平台](platform-acceptance.md)和[许可](license-evidence.md)。
