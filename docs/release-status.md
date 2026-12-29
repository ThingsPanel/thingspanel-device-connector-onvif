# 发布状态与验收边界

## 0.1.0

- 插件 ID：`onvif`，分类：`device`（安防消防场景）。
- 仓库：https://github.com/ThingsPanel/thingspanel-device-connector-onvif
- 仓库按MIT公开；SDK官方固定提交01080bb明确回溯授权v1.1.0，原许可与范围声明已随附。独立源码MIT，各第三方依赖保留原许可。
- Go SDK固定v1.1.0，按Kit托管运行身份和设备MQTT凭据分离。
- 已通过Go race、vet、Linux amd64/arm64编译和本地HTTP健康/表单读回。
- 模拟及真实验收分别见[协议](protocol-acceptance.md)、[媒体](media-acceptance.md)、[平台](platform-acceptance.md)。
- 不修改共享签名目录；catalog example只有本地候选，不能称正式安装目录。
- 尚无正式资源中心投稿回执，未执行审批。镜像摘要以最终实际构建/推送读回为准。

## 需补齐

1. SDK v1.1.0许可依据已补齐，镜像必须包含licenses目录。
2. 真实go2rtc解码与容器健康。
3. 独立真实ThingsPanel平台绑定和遥测读回。
4. 物理摄像头及授权现场WS-Discovery实测。
5. 正式镜像/投稿；签名目录由安装链路维护方处理。
