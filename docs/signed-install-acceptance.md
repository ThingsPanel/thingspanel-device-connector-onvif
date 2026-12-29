# 独立签名安装验收

当前结论：0.1.1 使用现有Agent策略、独立本地测试信任根完成了签名安装和完整容器生命周期，汇总见 `docs/evidence/signed-install-0.1.1.json`。0.1.0历史失败保留下文，未重写既有镜像或回执。

## 0.1.0 历史验收

最新结论：0.1.1官方制品已完成独立localtest签名目录→Agent prepare/grant/activate→HTTP健康→Agent重启读回→revoke/retire，插件与独立Agent已清理。该结果不代表正式发布签名或真实平台业务联调通过。

0.1.0历史结论：本地测试密钥的目录验签通过，篡改目录被拒绝；实际 Agent 安装在创建插件容器前被镜像元数据策略阻塞，不能报告安装/启动/重启/移除已通过。

使用官方已发布镜像索引摘要 `sha256:1fa7b664c499c7eb1f05fd2dfd31250409697b3fb60a902201b4ec55227a6bcd`，本地 arm64 镜像 config ID `sha256:a77ebb89c0f4b54cf0159cfb18e7970a8df8bda07b660a77851015859895da4e`，未修改镜像。

全部私有验收材料位于本仓 `.work-sign`，包括新生成 localtestkey ECDSA P-256 密钥、公钥、签名目录、独立 Agent 状态、控制 token 和回执。该目录已被仓库现有 `.work*/` 忽略规则排除，不使用正式发布签名，不写共享信任或签名目录。catalog id 保持 `onvif`，service_identifier 为 `onvif`；实例 `onvif.onvif-acceptance-20261229` 使用正式平台 API 签发的独立 tenant-scoped 运行身份（从私有文件读取，不写入本文）。

Agent从只读安装器源码 `/Volumes/KIOXIA/code/thingspanel-installer-develop-review/agent`，commit `81755ea9824da822a2d5e3b435f3328fce6a0938` 构建到本仓；API版本固定v1.44，运行于独立容器 `tp-onvif-localtest-agent`，专属网络 `tp-onvif-signed-acceptance`，专属 Unix socket `.work-sign/control.sock`。未调用共享 Agent，没有改后端 Agent 路由或其他组配置。由于 macOS 不能直接连接该 Linux bind-mount socket，控制请求使用容器内自行构建的 agentcall；控制 token 仅在容器内读取。

`localcatalogverify` 直接调用该安装器源码官方 `NewCatalogSource`/`Entries`，验证签名、有效期、schema与目录项：原始目录通过，目录附加一个空格后沿用原签名被拒绝。运行中的独立Agent `/v1/catalog`同样验签通过，并返回 `image_present=true`。

安装阻塞根因：Agent `prepare.go:496-503` 的 `safePreparationImage` 在 `ReviewedImageMetadata` 判断前无条件禁止 `Config.Labels`。正式镜像包含标准OCI标签 `org.opencontainers.image.licenses`、`org.opencontainers.image.revision`、`org.opencontainers.image.source`，因此 `/v1/prepare` 返回 `container preparation is outside the configured allowlist`。该行为也在现有lab固定源码0cd61d6中 `prepare.go:492-499` 确认。没有删除标签、修改镜像、修改Agent源码或跳过策略。未发送 grant/activate，未创建插件容器，故无容器生命周期成功证据。

可复现入口：`tools/signed-install-acceptance.py catalog`、`tools/signed-install-acceptance.py install`。本地结果包括 `.work-sign/receipt-catalog.json`、`.work-sign/receipt-prepare-rejected.json`、`.work-sign/tamper-verification.json` 和 `.work-sign/signed-install-evidence.json`。install入口依赖已准备好的独立Agent/目录与私有token文件，不能作为正式发布安装脚本使用。

后续：由安装器维护者明确标准OCI元数据的支持契约后，再对同一正式镜像重新做签名安装及生命周期验收；真实平台遥测验收单独记录，不将目录验签等同于安装通过。

收尾：独立验收Agent容器已停止并移除，专属network保留供本组同一正式摘要的业务链路验收使用。私有证据目录保留，未删除或影响其他组资源。

## 0.1.1 候选独立验收准备

后续候选将标准 source/license/revision 元数据保存在 OCI index annotations 和 provenance，使镜像 Config.Labels 保持空以符合现有显式允许规则；不修改 Agent 或验签策略，不重写0.1.0回执。新独立目录 `.work-sign-v011`，Agent容器 `tp-onvif-localtest-agent-v011`，新state/socket/control token，复用本地测试信任根。catalog id `onvif`、version `0.1.1`，使用新config image ID；正式索引摘要和config ID已完成核对，见下方实际结果。

初始计划的lab网络接入未执行；实际按后续约束使用独立网络，目录保留 `http://backend:9999` 与 `tcp://mosquitto:1883`，仅新增本组容器。唯一alias `tp-onvif-signed-acceptance-v011`，正式租户运行身份从同一私有文件读取，不改共享后端Agent路由。可用 `tools/signed-install-acceptance.py --v011 install` 执行，脚本逐步骤保留验签、prepare、grant、activate安全回执。准备阶段已完成，实际验收结果见下节；真实平台后端异常与Agent生命周期验收分开记录。

## 0.1.1 独立签名与容器生命周期实际结果

通过。官方索引 `sha256:94c0116f7d26e5cac76029087586f3c077cb78b9865b3970e602b79c4f33fbdb`，arm64 config `sha256:3a88647de20a6786b28e8f0a1165531a88046fa5ace071e22703e5479b6fafe0`，source `17247c40320b77324d0e0e96fa1b9ce03e4904e9`。通过Docker pull载入同一官方制品，实际JSON核实Config.Labels为空、entrypoint=/app；未转换或修改镜像，未改Agent/验签/允许规则。

实际步骤与回执：

- localcatalogverify与运行Agent目录验签通过，image_present=true。使用本仓私有localtestkey，仅供本地验收，不冒充正式签名。
- 正式API签发的tenant-scoped运行身份原样从私有文件读入；独立Agent accept-generation1、prepare、grant成功。实际插件名 `tp-agent-prepared-474eaa23814b3cee658cb870bb39d03300260cb9`，容器ID `c36736bdd50de4ff2ba109333a1f8311abac93fbb535ddd39c63154c2f6cb916`，64MiB/0.1CPU/16PID限制；独立Agent64MiB。
- activate首次因Docker start/inspect延迟返回unresolved，但只读inspect确认Running=true/OOM=false，HTTP /health返回200、正确onvif和instance。首次失败回执单独保留，不删除。
- 独立Agent实际restart后，正式status完整读回同一container/grant/lease与StartIntent，前后记录一致。依据Agent现有Activate同generation/同request_key分支及Docker start接受304的契约，仅重试一次原activate（不新增grant、不改状态），最终正式回执ok、started=true；再次HTTP健康200。
- 正式revoke返回ok、revoked=true、started=false、stop_intent=false。首次直接retire generation1被正常保护性拒绝，因为Retire要求已接受更新代。随后仅在独立Agent正式accept-generation2作清理墓碑，不prepare/grant任何新容器、不签发或注入新运行身份；retire旧generation1返回ok，Docker inspect确认旧容器不存在。
- 独立Agent容器已删除；专属network保留。未连接labnetwork、未修改共享backend/MQTT/Agent路由或其他组容器。

关键边界：本轮仅加入专属 `tp-onvif-signed-v011` 网络，目录保留backend/mosquitto逻辑地址，但无法连接lab服务，不产生新业务输入。共享后端当时Lua panic重启，真实平台遥测、告警与业务验收结果由独立平台记录说明。本结果只证明同一官方0.1.1制品在现有Agent策略下完成本地签名与容器生命周期，不能覆盖0.1.0历史失败或宣称正式签名安装成功。

汇总证据 `.work-sign-v011/signed-install-evidence-0.1.1.json`，另保留每步receipt、首次错误、重启前后status、健康、实际容器资源和移除检查。Docker拉取上限90秒、创建/重启35秒、读检查10–12秒、控制调用70秒，未无限重试，未重启共享Docker。控制复现脚本新增 `--v011`、`activate-retry`、`supersede-for-retire`；已撤销实例不能直接重复原generation安装，需新独立验收实例。
