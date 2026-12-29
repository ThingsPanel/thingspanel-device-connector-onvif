# License and publication evidence

Checked 2026-12-29. This is an engineering evidence record, not a legal opinion. Sources below are linked so reviewers can repeat the checks.

## Proposed project license

Recommend **MIT** for this independently written connector. The user requirement is an open-source implementation with broad reuse. MIT fits that requirement and does not introduce a reciprocal source-disclosure condition. The implementation should consist of independently authored protocol client logic and standard SOAP/XML data structures. Do not copy source, generated WSDL/XSD files, prose, or examples from another implementation or from ONVIF specifications into the repository.

The current source module declares `github.com/eclipse/paho.mqtt.golang v1.5.0` and `github.com/thingspanel/device-connector-sdk-go v1.1.0`, with gorilla/websocket, x/net/x/sync and the locked x/sys v0.22.0 dependency used for explicit multicast interface selection. The SDK's exact v1.1.0 tag resolves to `fa39f24ea7bdcbe781029ec515713e7804250134`; that old tree and module archive have no LICENSE file. A later official upstream commit `01080bb994fe7c1f882da1a1d90f127b42854413` adds `LICENSE_SCOPE.md` and explicitly applies the Apache-2.0 grant to the exact v1.1.0 source commit, with an instruction to include both the standard LICENSE and scope statement when redistributing it. The source and hashes are recorded in [THIRD_PARTY_NOTICES.md](../THIRD_PARTY_NOTICES.md), and exact upstream documents are preserved in `licenses/sdk-go/`.

The Paho v1.5.0 module archive contains its own LICENSE, NOTICE, EPL-2.0, and EDL-1.0 texts. Its NOTICE identifies `EPL-2.0 or BSD-3-Clause`. Exact package license files for the currently locked runtime dependencies and Go runtime have been copied under `licenses/`. No ONVIF library is declared in this project's current `go.mod`.

| Reference implementation | Fixed upstream commit checked | SPDX | Relevance and boundary |
| --- | --- | --- | --- |
| [AlexxIT/go2rtc](https://github.com/AlexxIT/go2rtc/tree/d9f8b7ab499831d312135a34bd5ed6d03cd776dc) | `d9f8b7ab499831d312135a34bd5ed6d03cd776dc` | MIT | Existing media relay/testing reference. Its license notice is required only if its code is copied or redistributed. This project is not a go2rtc fork and must not include its source. |
| [use-go/onvif](https://github.com/use-go/onvif/tree/de897326248f08cff07e0191d1c3edb9913e98cd) | `de897326248f08cff07e0191d1c3edb9913e98cd` | MIT | ONVIF Go client reference. No code or generated definitions are to be copied. |
| [Home Assistant Core ONVIF integration](https://github.com/home-assistant/core/tree/2175b4e231e6f8101f51fde3a2faa1e1eb3f6468/homeassistant/components/onvif) | `2175b4e231e6f8101f51fde3a2faa1e1eb3f6468` | Apache-2.0 (repository) | Functional comparison only. Integration declares separate Python requirements (`onvif-zeep-async`, `onvif_parsers`, `WSDiscovery`). It is not a source dependency of this Go connector. |

The repository-wide license metadata was checked with GitHub's license endpoint at those commits. That endpoint is evidence of repository license metadata, not a substitute for examining all files when copying any material. No third-party implementation code has been copied as part of this evidence task.

The connector scaffold copied from the ThingsPanel connector kit was explicitly authorized by the user for this repository. The kit has no root-level license file. This is a project-specific authorization to reuse the identified scaffold and does not make other kit files or unrelated repositories available under a new license.

## ONVIF specification and brand use

The [ONVIF Network Interface Specifications index](https://www.onvif.org/profiles/specifications/) and [Core Specification](https://www.onvif.org/specs/core/ONVIF-Core-Specification.pdf) are the normative references. The Core specification's notice permits recipients to copy, distribute, publish, or display the document when the copyright notice, license, and disclaimer remain with every copy. This permission concerns the document. It is not a blanket license to redistribute ONVIF text/schema material without notices, nor does the disclaimer promise that implementing the specification is free of third-party patent rights.

This project should link to the official specification pages and describe protocol interoperability plainly. Do not use ONVIF logos, certification marks, or wording that implies official conformance or endorsement. The [ONVIF Brand Standards](https://www.onvif.org/ch/wp-content/uploads/sites/3/2023/07/onvif-brand-standards-20230712.pdf) reserve conformance claims for products registered as conformant. The [ONVIF patent declarations page](https://www.onvif.org/profiles/specifications/patent-declarations/) further says ONVIF takes no position on the validity or scope of declared rights and does not claim an independent rights search. Public specification availability therefore does not establish patent clearance.

## Duplicate checks

- GitHub organization search, read-only, for `ThingsPanel` repositories matching `onvif OR rtsp` returned one nearby result: [thingspanel-device-connector-ezviz](https://github.com/ThingsPanel/thingspanel-device-connector-ezviz), an EZVIZ cloud connector. A second search for organization repositories matching device/camera also returned that EZVIZ result. It is brand/cloud-specific and does not appear to duplicate generic LAN ONVIF discovery, profile/stream URI retrieval, event subscription, or manual RTSP configuration.
- Public resource-center search on 2026-12-29 for `onvif`, `rtsp`, and Chinese camera-surveillance terms found [萤石云摄像头设备模板](https://r.thingspanel.cn/marketplace/598e95a5-4bd4-44cf-9998-3a366796a19d). Its listing describes EZVIZ cloud access and two model fields. No generic ONVIF/RTSP plugin appeared in indexed results. This is a public-search result, not an authenticated exhaustive catalog query. The publishing owner should still perform the publisher's prevalidation immediately before submission and retain that response as the authoritative duplicate check.

## Verification caveats

The commits above pin the comparison snapshot, not the final dependency state of the connector. Re-run the dependency license inventory against the final `go.mod`/`go.sum`, container contents, and generated artifacts before release. This record does not claim ONVIF conformance, patent clearance, real-camera compatibility, or marketplace approval.
