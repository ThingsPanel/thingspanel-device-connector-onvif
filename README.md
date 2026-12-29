# ThingsPanel ONVIF + RTSP 边缘接入

在已授权的局域网中发现 ONVIF 摄像头，或使用指定设备地址接入；读取设备资料、主辅流 URI、在线状态及 PullPoint 移动事件。纯 RTSP 摄像头可手动配置主辅流，只提供 RTSP 控制链路在线检测，不提供移动告警。

## 接入

1. 在可访问摄像头的边缘主机安装插件，运行身份和 MQTT 地址由 ThingsPanel Agent 注入。
2. 在租户接入点选择 `onvif`，填写设备服务完整地址，例如 `http://192.0.2.10/onvif/device_service`，账号、密码分别填写。也可启用已授权的局域网发现并指定主机接口名称；发现仅执行一次、3 秒、IPv4 UDP 3702，不跨网络自动扫描。
3. 选择发现设备并绑定到设备模板。主辅流默认按分辨率选取最大和最小 Profile；需要时设置 `main_profile` / `sub_profile`。只有一个 Profile 时只提供主流。
4. 需要移动告警时打开 `events_enabled`。设备必须支持 ONVIF Events PullPoint，且设备时间与主机时间应同步。订阅会续订，断线或续订失败后会重新建立。
5. 纯 RTSP 选择 `rtsp`，填写不含账号密码的 `rtsp_uri` 和可选 `sub_rtsp_uri`。凭据仍用独立字段。在线状态表示 DESCRIBE 返回视频 SDP；视频能否实际解码以 go2rtc 播放验证为准。

本插件没有 PTZ、录像控制、转码和转流命令。多播发现需要边缘网络允许 UDP 3702；容器桥接网络往往不能发现宿主机局域网设备，可使用指定地址，或由运维配置受控的发现网络。

## go2rtc 播放

使用已部署的 go2rtc 管理源和对外播放。将原始源 URI 与凭据在边缘私有配置中交给 go2rtc，然后按其真实主机/端口生成 RTSP/WebRTC 出口。不要把密码 URI 写入平台遥测或公开配置。插件只上报去掉 userinfo、全部查询参数及 fragment 的 URI；需要签名查询参数的摄像头应在边缘私有配置中保存完整地址。去敏后的元数据 URI 不是保证可直接播放的链接。

现有 ThingsPanel go2rtc 适配器的具体版本限制及真实媒体测试见 [媒体验收](docs/media-acceptance.md)。请核对出口主机、端口、编解码及浏览器支持，不应假定摄像头在线就代表浏览器可播放。

## 上报数据

`online`、`mode`、`observed_at`、`manufacturer`、`model`、`firmware`、`serial_number`、`profiles`、`main_stream_uri`、`sub_stream_uri`、`motion_supported`，以及事件出现时的 `motion`、`motion_time`、`motion_events`。事件保留设备 UTC 时间、主题和 PropertyOperation，不人为生成告警复位。`motion_supported` 表示当前订阅拉取成功，静默时不推断移动状态。`connection_error`、`media_error`、`event_error` 分开表示连通、媒体资料与事件问题。

本项目独立代码采用 MIT。依赖许可和分发状态以 [许可依据](docs/license-evidence.md) 及各依赖声明为准。

固件只提供 Media2、厂商私有告警、IPv6 发现、跨主机服务地址或额外挑战认证时可能不兼容。RTSP(S) 仅检测视频 SDP，不监测持续帧流。无真实设备依据时不承诺特定品牌或型号兼容。

## 本地验证

Go 1.22 或以上，SDK 固定 v1.1.0：

```sh
go test -race ./...
go build -o connector .
CONNECTOR_SERVICE_IDENTIFIER=onvif CONNECTOR_INSTANCE_ID=onvif-local CONNECTOR_LISTEN_ADDR=127.0.0.1:59481 ./connector
curl http://127.0.0.1:59481/health
```

HTTP 回调必须仅允许平台访问，部署在受控网络中。运行服务身份使用 `TP_PLUGIN_RUNTIME_TOKEN` 或 SDK 的文件配置；摄像头凭据仅保存在租户接入点。启动、变更通知和定期对账会重新读取绑定；解绑时清理 MQTT 连接并取消订阅。不要向公网开放插件 HTTP 或 go2rtc 管理接口。

[官方接口映射](docs/official-mapping.md) · [许可依据](docs/license-evidence.md) · [第三方声明](THIRD_PARTY_NOTICES.md)
