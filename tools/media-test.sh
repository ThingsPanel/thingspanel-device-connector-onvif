#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "$0")/.." && pwd)"
WORK="$ROOT/.work-media"
mkdir -p "$WORK"
cat >"$WORK/mediamtx.yml" <<'CONFIG'
logLevel: info
rtsp: true
rtspAddress: 127.0.0.1:59484
authMethod: internal
authInternalUsers:
  - user: publisher
    pass: qa-publish-pass
    ips: []
    permissions:
      - action: publish
        path: testcam
      - action: read
        path: testcam
paths:
  testcam:
    source: publisher
CONFIG
cat >"$WORK/go2rtc.yaml" <<'CONFIG'
api:
  listen: 127.0.0.1:59554
rtsp:
  listen: 127.0.0.1:59485
webrtc:
  listen: 127.0.0.1:59555
streams:
  testcam: rtsp://publisher:qa-publish-pass@127.0.0.1:59484/testcam
  testcam-sub: rtsp://publisher:qa-publish-pass@127.0.0.1:59484/testcam
CONFIG
cleanup() {
  if [[ "${KEEP_MEDIA_TEST_SERVERS:-0}" == "1" && "${1:-}" != "force" ]]; then
    printf 'Kept servers running with PIDs %s %s %s\n' "${PUBLISHER_PID:-}" "${GO2RTC_PID:-}" "${MEDIAMTX_PID:-}"
    return
  fi
  for pid in "${PUBLISHER_PID:-}" "${GO2RTC_PID:-}" "${MEDIAMTX_PID:-}"; do
    if [[ -n "$pid" ]]; then kill "$pid" 2>/dev/null || true; wait "$pid" 2>/dev/null || true; fi
  done
}
trap cleanup EXIT INT TERM

"$WORK/mediamtx" "$WORK/mediamtx.yml" >"$WORK/mediamtx.log" 2>&1 & MEDIAMTX_PID=$!
"$WORK/go2rtc" -config "$WORK/go2rtc.yaml" >"$WORK/go2rtc.log" 2>&1 & GO2RTC_PID=$!
sleep 2

# A rejected publisher proves source-side RTSP credentials are enforced.
set +e
timeout 5 ffmpeg -hide_banner -loglevel error -re -f lavfi -i 'testsrc2=size=640x360:rate=15' -an -c:v libx264 -preset ultrafast -tune zerolatency -g 15 -f rtsp -rtsp_transport tcp 'rtsp://publisher:wrong-pass@127.0.0.1:59484/testcam' >"$WORK/wrong-publish.log" 2>&1
WRONG_AUTH=$?
set -e

# Publish a silent synthetic test pattern into the authenticated upstream RTSP server.
ffmpeg -hide_banner -loglevel warning -re -f lavfi -i 'testsrc2=size=640x360:rate=15' -an -c:v libx264 -preset ultrafast -tune zerolatency -g 15 -f rtsp -rtsp_transport tcp 'rtsp://publisher:qa-publish-pass@127.0.0.1:59484/testcam' >"$WORK/publisher.log" 2>&1 & PUBLISHER_PID=$!
sleep 4

# Decode actual frames through the go2rtc RTSP output route.
timeout 12 ffprobe -v error -rtsp_transport tcp -read_intervals '%+3' -show_entries stream=codec_name,width,height,codec_type -show_entries frame=media_type,key_frame -of json 'rtsp://127.0.0.1:59485/testcam' >"$WORK/frames-before.json" 2>"$WORK/probe-before.log"
timeout 12 ffmpeg -hide_banner -loglevel error -rtsp_transport tcp -i 'rtsp://127.0.0.1:59485/testcam' -frames:v 10 -an -f null - >"$WORK/decode-before.log" 2>&1
ONVIF_TEST_RTSP_URI='rtsp://127.0.0.1:59485/testcam' go test -race -count=1 -run TestLiveGo2RTCControlPath -v . >"$WORK/plugin-live-test.log" 2>&1

# Stop only this test publisher, verify missing frames, then republish and decode again.
kill "$PUBLISHER_PID"; wait "$PUBLISHER_PID" 2>/dev/null || true; unset PUBLISHER_PID
sleep 3
set +e
timeout 7 ffmpeg -hide_banner -loglevel error -rtsp_transport tcp -i 'rtsp://127.0.0.1:59485/testcam' -frames:v 10 -an -f null - >"$WORK/decode-outage.log" 2>&1
OUTAGE=$?
set -e
ffmpeg -hide_banner -loglevel warning -re -f lavfi -i 'testsrc2=size=640x360:rate=15' -an -c:v libx264 -preset ultrafast -tune zerolatency -g 15 -f rtsp -rtsp_transport tcp 'rtsp://publisher:qa-publish-pass@127.0.0.1:59484/testcam' >"$WORK/publisher-recovery.log" 2>&1 & PUBLISHER_PID=$!
sleep 5
timeout 12 ffprobe -v error -rtsp_transport tcp -read_intervals '%+3' -show_entries stream=codec_name,width,height,codec_type -show_entries frame=media_type,key_frame -of json 'rtsp://127.0.0.1:59485/testcam' >"$WORK/frames-after.json" 2>"$WORK/probe-after.log"
timeout 12 ffmpeg -hide_banner -loglevel error -rtsp_transport tcp -i 'rtsp://127.0.0.1:59485/testcam' -frames:v 10 -an -f null - >"$WORK/decode-after.log" 2>&1

printf 'wrong_auth_exit=%s\noutage_decode_exit=%s\n' "$WRONG_AUTH" "$OUTAGE"
curl -fsS http://127.0.0.1:59554/api/streams | sed -E 's#(rtsp://)[^/@:]+:[^/@]+@#\1[REDACTED]@#g' >"$WORK/api-streams-redacted.json"
if [[ "${KEEP_MEDIA_TEST_SERVERS:-0}" == "1" ]]; then
  echo 'Test complete. Servers remain active until this command session is interrupted.'
  wait "$MEDIAMTX_PID"
fi
