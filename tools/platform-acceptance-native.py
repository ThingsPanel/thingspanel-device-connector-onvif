#!/usr/bin/env python3
"""Native independent Mosquitto + real connector; HTTP platform and RTSP are mocks."""
import contextlib,json,os,pathlib,socket,socketserver,subprocess,threading,time,urllib.request
ROOT=pathlib.Path(__file__).resolve().parents[1];WORK=ROOT/'.work-platform';WORK.mkdir(exist_ok=True)
class RTSP(socketserver.BaseRequestHandler):
 def handle(self):
  self.request.recv(8192);sdp=b'v=0\r\nm=video 0 RTP/AVP 96\r\n';self.request.sendall(b'RTSP/1.0 200 OK\r\nCSeq: 1\r\nContent-Length: '+str(len(sdp)).encode()+b'\r\n\r\n'+sdp)
rtsp=socketserver.ThreadingTCPServer(('127.0.0.1',59494),RTSP);threading.Thread(target=rtsp.serve_forever,daemon=True).start()
from http.server import ThreadingHTTPServer,BaseHTTPRequestHandler
state={'reads':0,'heartbeats':0}
class Platform(BaseHTTPRequestHandler):
 def log_message(self,*args):pass
 def do_POST(self):
  self.rfile.read(int(self.headers.get('Content-Length',0)))
  if self.headers.get('Authorization')!='Bearer local-runtime-acceptance':self.send_error(401);return
  data=None
  if self.path.endswith('/service/access/list'):
   state['reads']+=1;data=[{'voucher':{'mode':'rtsp','rtsp_uri':'rtsp://127.0.0.1:59494/live'},'devices':[{'id':'native-e2e','device_number':'native-e2e','protocol_config':{},'voucher':{'username':'local-device-acceptance'}}]}]
  elif self.path.endswith('/heartbeat'):state['heartbeats']+=1
  self.send_response(200);self.send_header('Content-Type','application/json');self.end_headers();self.wfile.write(json.dumps({'data':data}).encode())
platform=ThreadingHTTPServer(('127.0.0.1',59492),Platform);threading.Thread(target=platform.serve_forever,daemon=True).start()
(WORK/'mosquitto.conf').write_text('listener 59491 127.0.0.1\nallow_anonymous true\npersistence false\n')
processes=[]
def start(args,**kw):p=subprocess.Popen(args,**kw);processes.append(p);return p
try:
 with open(WORK/'native-broker.log','wb') as blog,open(WORK/'native-connector.log','wb') as clog:
  start(['/opt/homebrew/sbin/mosquitto','-c',str(WORK/'mosquitto.conf')],stdout=blog,stderr=blog)
  time.sleep(.4)
  sub=start(['/opt/homebrew/bin/mosquitto_sub','-h','127.0.0.1','-p','59491','-t','devices/telemetry','-C','2','-W','20'],stdout=subprocess.PIPE,stderr=subprocess.PIPE)
  env=dict(os.environ,CONNECTOR_SERVICE_IDENTIFIER='onvif',CONNECTOR_INSTANCE_ID='native-isolated-acceptance',CONNECTOR_LISTEN_ADDR='127.0.0.1:59493',THINGSPANEL_BACKEND_URL='http://127.0.0.1:59492',TP_PLUGIN_RUNTIME_TOKEN='local-runtime-acceptance',TP_MQTT_BROKER='tcp://127.0.0.1:59491',SERVICE_SYNC_INTERVAL='5s')
  connector=start([str(WORK/'connector-native')],env=env,stdout=clog,stderr=clog)
  for _ in range(40):
   try:
    urllib.request.urlopen('http://127.0.0.1:59493/health',timeout=.3);break
   except Exception:time.sleep(.1)
  before=state['reads'];req=urllib.request.Request('http://127.0.0.1:59493/api/v1/plugin/notification',data=b'{"event_type":"device_add"}',headers={'Content-Type':'application/json'})
  assert urllib.request.urlopen(req,timeout=2).status==200
  payload,err=sub.communicate(timeout=23);messages=[json.loads(line) for line in payload.splitlines()];assert len(messages)==2,messages
  for m in messages:assert m['online'] is True and m['mode']=='rtsp' and m['motion_supported'] is False,m
  assert state['reads']>before,state
  result={'result':'PASS','platform':'HTTP mock, not real ThingsPanel','broker':'independent native Mosquitto loopback 59491','connector':'actual compiled executable','telemetry_messages':len(messages),'notification_triggered_readback':True,'state':state,'sample':messages[-1]}
  (WORK/'native-result.json').write_text(json.dumps(result,ensure_ascii=False,indent=2));print(json.dumps(result,ensure_ascii=False))
finally:
 for p in reversed(processes):
  if p.poll() is None:p.terminate()
 for p in processes:
  try:p.wait(timeout=3)
  except subprocess.TimeoutExpired:p.kill()
 platform.shutdown();rtsp.shutdown()
