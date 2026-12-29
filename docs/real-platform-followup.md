# 真实本地平台补验收

本轮使用既有隔离验收平台 `http://127.0.0.1:58140` / API `58145`，平台后端正式镜像摘要 `eb1409e8804845420f634a74c314ffc6debd580e52c19d4e6ce8cb8d8e7b0281`。只创建本任务新租户及以下数据，未使用已有租户设备。账号保存在本机验收索引，凭据不进入仓库。

| 对象 | ID |
| --- | --- |
| Tenant | `5219a060` |
| 服务 | `f867f41c-fd99-4ecd-954e-cfe77befc288` |
| 接入点 | `878276b1-65bb-4c73-1bf4-1baf4a1ec52e` |
| 物模型 | `316f8114-d41b-a13b-1fa3-c836183ff20f` |
| 设备配置 | `40d721b5-e9d7-068f-01f9-e21d3f7201d9` |
| 设备 | `1593ef89-1c3f-d184-ccab-1d6bc4627dfc` |

## 已实测

1. 新租户创建、登录及正式 `/plugin/runtime/identity` 签发 tenant-scoped 身份，通过。既有admin凭据仅从授权索引对应验收环境读取。
2. 使用正式0.1.0固定摘要的arm64容器，非root、只读根、cap-drop ALL、128MiB/0.5CPU。平台真实回调表单、使用WSSE认证指定ONVIF地址，发现并绑定明确名为 `ONVIF-SIMULATOR-NOT-HARDWARE` 的模拟相机。
3. 通过真实 `GET /telemetry/datas/current/{device_id}` 读回12个字段，含型号/厂商/固件/主辅流URI/online/observed_at。直接按该设备查询PostgreSQL `telemetry_current_datas` 读回同值，证明真实入库。
4. 平台主辅流URI不含userinfo/query/fragment。同一无音频testsrc2合成源的go2rtc HTTP出口读31帧，H.264 640×360，ffmpeg解10帧成功。两个流是同源的两个逻辑别名，未宣称独立真实子码流。Docker部署中的host别名不应当作原生浏览器播放地址；客户端使用实际go2rtc出口。
5. 0.1.0真实暴露引用参数XML缺陷，严格解析报duplicate xmlns，event_error=true。源码0.1.1已修，严格SOAP/WSSE、默认/继承/不同默认QName上下文回归及race/vet通过。中间本地候选实际Pull/Renew成功，平台曾读回motion_supported=true；这不等于移动状态true/false的完整平台验收。

原始只含安全遥测的0.1.0读回、容器配置及视频核验见 `docs/evidence/`；认证请求只在私有忽略目录，不发布。

## 未通过及环境阻塞

- 补测时既有后端在 `LuaExecutor.ExecuteDecode` / `gopher-lua state.go:1448` nil pointer崩溃并反复重启，API58145拒绝连接或超时。本任务只保存脱敏调用栈，停止了自己的业务容器，没有重启/修改共享后端或其他组脚本。本组设备配置的data_scripts查询为空；不据此猜测其他组数据或完整根因。
- 移动状态true/false、错误状态恢复、离线/重连、纯RTSP在真实平台绑定、容器重启后的真实平台重新读回仍未完成，不计为通过。0.1.1对应的独立回归/模拟MQTT测试已通过，但不能替代这些实测。
- 没有真实摄像头账号/授权目标，未扫描物理局域网。
- 独立签名安装、Agent重启读回、撤销移除另见 `signed-install-acceptance.md`，不与真实平台业务验收混算。

## 复现范围

`tools/onvif-synthetic-camera.py` 生成私有合成相机凭据并在回环59486服务；`tools/media-test.sh` 生成无音频合成视频，使用回环59484/59485/59554/59555。平台创建流程通过正式service/access/device API完成，输入和ID仅保留于本任务 `.work-real/`，原始凭据不公开。后续恢复时只使用本任务租户、模板及设备，不改既有共享数据。
