# 平台独立验收状态

本任务为 ONVIF 插件创建了独立社区版验收草案 `.work-platform/compose.yml`：ThingsPanel backend v1.4.9、本地 TimescaleDB 14、Redis 7，全新数据库卷、随机生成的数据库密码与 JWT 密钥、独立 `onvif-acceptance-private` 网络，仅监听本机 59490。没有复制既有部署凭据、机器身份或签名目录。私有配置在 Git 忽略目录，不应发布。

当前不能声称真实 ThingsPanel 平台绑定或遥测验收完成。Docker daemon 的 mutation 调用在高负载环境持续数分钟；首次 compose up 创建了专属网络和 postgres/redis 容器，但检查时容器仅处于 Created，backend 在稍后的检查中也已创建但尚未启动，平台尚未进入初始化阶段。使用 8 到 12 秒超时的只读检查和启动调用可复现延迟；未重启 Docker、未更改其他容器或网络。此阻塞属于当前运行环境，尚无证据证明缺少具体平台业务初始化模块。

已完成的替代证据明确属于模拟平台：

- `camera_test.go::TestRestartReconcileReadback` 使用真实 SDK PlatformClient 向本地 HTTP 模拟器发送正式 `/api/v1/plugin/service/access/list` 请求，验证授权头、重启恢复、摄像头账号与设备 token 分离、稳定读回保留会话，以及平台删除后解绑。
- `camera_test.go::TestBindingUpdateDeleteAndNotification` 验证配置更新替换会话、保留 token、通知触发读回、解绑清理。
- ONVIF HTTP 模拟器验证设备资料、双流、订阅、移动事件、续期失败后重建和断线；三种模拟品牌风格覆盖 XML 前缀、Capabilities 回退和 Profile 次序。不能据此宣称真实品牌兼容。
- `rtsp_test.go` 使用独立 TCP RTSP 模拟器验证 Basic/Digest 成功、错误密码拒绝、断线拒绝与新连接恢复。
- `go test -race ./...` 通过。

未完成：真实平台登录/绑定/数据库遥测读回、物理摄像头与物理网络发现。Docker 环境恢复响应后，继续使用本专属 compose，不复用现有社区版实例，不复制共享部署身份。

## 原生独立 broker 端到端替代验收：通过

命令：`go build -o .work-platform/connector-native . && python3 tools/platform-acceptance-native.py`。

使用实际新编译的插件进程、独立原生 Mosquitto（127.0.0.1:59491）、HTTP 模拟平台（59492）、插件 HTTP（59493）、RTSP TCP 模拟器（59494）。已接收并解析 2 条实际 MQTT telemetry，online=true、mode=rtsp、motion_supported=false；HTTP 通知响应200并触发平台绑定重新读回（共4次读取、1次心跳）。脚本结束已关闭其自行创建的原生进程。结果保存在 `.work-platform/native-result.json`。这证明实际插件→真实独立MQTT broker→订阅读取链路，但平台与摄像头仍为模拟，不能称真实 ThingsPanel 遥测入库。

真实平台重试仍被Docker启动延迟阻塞，独立容器检查结果：backend `7d93a98c831f`、redis `50a50a8f635e`、postgres `c44b7133c0e7` 均 Created；59490 health 连接失败。专属启动调用45秒超时，未改动共享服务。保留这些独立未运行资源与复现配置，不在本轮反复启动。

补充：GitHub Actions 的隔离 Linux amd64 runner 已通过实际插件容器 smoke：UID/GID 10001、只读根、cap-drop ALL、no-new-privileges，健康/表单读回及重启成功。该验证不连接真实ThingsPanel后端；arm64镜像的运行时未单独验收。最终构建链接见发布状态。
