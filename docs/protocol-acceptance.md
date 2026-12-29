# ONVIF 协议与状态验收

独立实现依据 ONVIF 公开 Core/Media1/Events 契约，未复制第三方 ONVIF 客户端代码。
官方入口：https://www.onvif.org/specs/core/ONVIF-Core-Specification.pdf 、https://www.onvif.org/ver10/media/wsdl/media.wsdl 、https://www.onvif.org/ver10/events/wsdl/event.wsdl 。Core PDF 已在线核实；后两份 WSDL 浏览工具不提供内容解析，不将此记为实际设备验证。

可复现命令：`go test -race ./...`。

已验证：

- 标准 SOAP/WSSE 请求、MD5/SHA-256 及 sess HTTP Digest、双 Profile 主辅流选择；协议 XML 以本地元素名解析，兼容命名空间前缀差异。
- ONVIF HTTP 模拟器完整检查：设备资料→服务地址→双 Profile→主辅 URI→订阅→移动事件；实际发送订阅 ReferenceParameters SOAP 头，带 WSA MessageID / ReplyTo。
- 订阅按设备 CurrentTime 和 TerminationTime 的差值换算本地到期；时间缺失或无效明确失败，不猜测寿命。Renew 失败会取消订阅，下轮重新创建。断线设备检查失败。PullMessages 仅请求 PT2S，避免超过总检查期限；静默空事件正常返回。
- 移动状态 true/false 保留设备时间和 PropertyOperation；非法时间跳过，UTC 转换验证通过，不虚构告警恢复。
- 绑定新增→配置更新替换会话并保留平台 token→解绑清理；通知触发平台读回；重启后按 SDK 接口模拟恢复绑定并区分摄像头账号与平台 token，稳定读回保留会话，平台移除解绑。
- 服务请求端点禁止内嵌账号密码、敏感 query、跨主机端点、重定向；错误不带远端 SOAP 故障正文及密码。上报 URI 删除 userinfo、全部 query、fragment。
- 发现必须显式授权、指定接口、大于0且不超过10秒的超时；仅绑定该接口 IPv4 地址，响应必须关联本次 Probe，XAddr IP 必须与 UDP 来源一致，不按候选地址自动登录。

未验证与边界：

- 无真实品牌摄像头/物理移动告警验收；HTTP 模拟代表契约行为，不代表品牌兼容性认证。
- 发现仅 IPv4，不提供 IPv6、DNS 型发现 XAddr、跨网络自动扫描；未在物理局域网发送发现探针。
- Media1 已实现，Media2 未实现。设备服务、媒体、事件和 RTSP 端点限定同 hostname；使用其他地址的多宿主摄像头需后续显式白名单能力。
- WSSE 时间由本机 UTC 生成，未实现设备时钟偏移自动修正。设备返回带 userinfo 或敏感 query 的流 URI 会拒绝；须在摄像头端配置无凭据 URI，通过独立账号密码接入。
- ONVIF 地址存活/RTSP DESCRIBE 不证明真实帧可播放；go2rtc 媒体链路验收由单独记录证明。

补充：三种纯模拟品牌风格覆盖XML前缀/默认命名空间、GetServices失败后GetCapabilities回退、Profile次序变化；TCP RTSP Basic/Digest正确密码、错误密码、断线与新连接恢复均通过。均非真实品牌或真实平台验收。

## 指定接口发现的出口约束修复

审查发现：只将 UDP 源地址绑定到选定 IPv4，尚未明确设置组播出口接口。现使用已锁定的 `golang.org/x/net/ipv4` v0.27.0 设置 `SetMulticastInterface(iface)` 与 `SetMulticastTTL(1)`，设置失败即停止发现，不扩大授权范围。公开 Discover 仍固定向239.255.255.250:3702发送，未增加可配置扫描目标。

新增 `TestDiscoveryLoopbackProbeAndFiltering` 使用内部目标参数将完整 Probe/ProbeMatches UDP 交换限制在127.0.0.1：验证Probe的MessageID、Action、To、类型，发送不关联响应、跨来源IP的XAddr、含userinfo的XAddr、合法与重复响应，预期只返回一个合法候选。这属于WS-Discovery全流程模拟，仍不是物理LAN/品牌设备发现验收。测试通过：`go test -race -run TestDiscoveryLoopbackProbeAndFiltering -count=3 .` 连续3次通过；根代理全量race与vet亦通过。依赖保持x/net v0.27.0，补齐其既有x/sys v0.22.0。

## ReferenceParameters 命名空间缺陷与未发布候选修复

真实本地平台绑定正式0.1.0镜像后，设备遥测可读回，但事件订阅报告event_error。严格XML解析确认插件发送的SubscriptionID头包含重复xmlns属性；模拟器原始订阅响应只有一个合法xmlns，问题来自插件将解码保留的xmlns属性和xml.Marshal自动生成的默认命名空间同时输出。Go encoding/xml自身接受重复属性，既有宽松测试因此未发现。私有捕获请求含认证材料，仅保存在私有目录，未复制到测试、文档或发布材料。

先用不含凭据的独立合成回归 `.work-real/namespace-regression` 复现原源码失败，再局部修复ReferenceParameters序列化：每个元素只输出一次默认命名空间；递归保留祖先及子节点的显式前缀声明，使QName属性值/文本所需前缀仍有效；命名空间属性转成已声明前缀，WS-Addressing IsReferenceParameter确保唯一。

`onvif_namespace_test.go` 覆盖默认与继承前缀两类声明，并检查Pull/Renew/Unsubscribe完整SOAP（包括WSSE头）、属性唯一性、QName前缀绑定、嵌套命名空间和引用参数标记。`go test -race ./...`（2.014s）及`go vet ./...`通过。该修复尚未发布或投稿；正式0.1.0镜像及其事件失败结论不变，后续候选版本需另做实际平台告警联调。

候选补充回归：当前缀元素的命名空间与原默认命名空间不同，保留原默认命名空间上下文，并用原有或新生成前缀表示元素；避免改变未加前缀QName值的上下文。新增本地声明/祖先继承两种测试，覆盖Kind属性及文本SomeType，元素命名空间仍正确。最终 `go test -race ./...`（1.916s）和 `go vet ./...`通过，仍未提交或发布。
