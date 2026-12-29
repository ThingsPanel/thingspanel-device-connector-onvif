# ONVIF 插件媒体链路验收记录

## 范围

本记录只覆盖模拟 RTSP 源经 go2rtc 输出后的视频解码、鉴权拒绝、断线和恢复。模拟源由 ffmpeg 生成无音频测试图，不代表任何摄像机品牌、ONVIF 发现或 PTZ/告警能力。用户未提供真实摄像机或账号，因此真实硬件测试未执行。

## 当前 go2rtc 适配器限制

核对对象为 `/Volumes/KIOXIA/code/thingspanel-adapter-go2rtc`，HEAD `8162ed52cf1f1eb969b2d5d7be4f50870b515162`。本次只读源码检查，未改该仓库。

- `internal/protocol/plugins/go2rtc/handler.go` 的 `AddStream` 用 `fmt.Sprintf` 拼接 `src` 和 `name`，未进行 URL query 编码。含 `@`、`&` 等字符的 RTSP URI 可能解析错误。
- `ListStreams` 读取 go2rtc producer URL 后原样放入 `StreamInfo.URL` 和 `Sources`，并按 URL 写日志。若上游 URI 带用户名或密码，API 响应和日志可能泄漏凭据。
- 播放 URL 使用硬编码主机 `192.168.31.205` 以及端口 `8554`、`1984`，没有结合实际监听地址或部署映射。
- 该适配器通过 HTTP API 管理 go2rtc 流和定期同步流列表。源码没有 ONVIF、WS-Discovery、事件订阅或设备在线探测实现。

## 隔离测试环境

- 宿主机工具：Docker 29.8.2，ffmpeg / ffprobe 8.0.1，macOS arm64。
- Docker Hub 拉取直连遇到 registry EOF，Docker 对运行容器的变更调用在本机阻塞。改用官方 release 的 macOS arm64 二进制，避免启动或重启任何现有容器。
- 独立本机端口：MediaMTX RTSP `127.0.0.1:59484`，go2rtc RTSP `127.0.0.1:59485`，go2rtc API `127.0.0.1:59554`。
- 运行配置、二进制、临时日志和 ffprobe JSON 放在忽略目录 `.work-media/`。脚本 `tools/media-test.sh` 会重建两份本地配置并生成合成媒体。此目录不应提交。
- 测试账号是临时合成值，只用于回环地址。对外记录不得包含原始 URI 或密码。

## 可复现步骤

1. 在 macOS arm64 下载并解压 go2rtc v1.9.8 `go2rtc_mac_arm64.zip` 和 MediaMTX v1.15.5 `mediamtx_v1.15.5_darwin_arm64.tar.gz` 到 `.work-media/`，添加执行权限。
2. 确认 ffmpeg、ffprobe、curl 可用且端口 59484、59485、59554 空闲。
3. 执行 `tools/media-test.sh`。
4. 检查 `.work-media/frames-before.json` 和 `frames-after.json` 中是否有 `codec_type=video`、宽高与视频帧记录。解码命令的输出状态须为成功。
5. 检查 `.work-media/wrong-publish.log` 中是否因鉴权失败而拒绝错误密码。`decode-outage.log` 应在源断开时无帧/失败，恢复发布后应重新解出帧。
6. API 结果只写入经过 URI 密码替换的 `api-streams-redacted.json`。原始媒体 URI 不得复制到公开记录。

## 实际运行结果

待本次隔离运行完成后填写。不能把脚本预期当成通过证据。

## 未覆盖项

未连接真实摄像头，未核验 ONVIF profile/URI、厂商兼容、子码流、移动告警、实际内网链路和 ThingsPanel 播放器。容器运行路径未测试。这里的验证只能说明给定版本下模拟 RTSP 到 go2rtc RTSP 输出可否解码。
