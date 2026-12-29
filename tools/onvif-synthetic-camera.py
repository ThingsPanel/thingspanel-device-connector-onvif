#!/usr/bin/env python3
"""Authorized local SOAP fixture; generated credentials and state stay in .work-real."""
import os,json,pathlib,threading,time,datetime,xml.etree.ElementTree as ET,base64,hashlib,secrets
from http.server import ThreadingHTTPServer,BaseHTTPRequestHandler
ROOT=pathlib.Path(os.environ.get("TP_ONVIF_FIXTURE_DIR",str(pathlib.Path(__file__).resolve().parents[1]/".work-real")))
ROOT.mkdir(parents=True,exist_ok=True,mode=0o700)
creds=ROOT/'camera.private.json'
if not creds.exists():
 creds.write_text(json.dumps({'username':'onvif-simulator','password':secrets.token_hex(16)}));creds.chmod(0o600)
C=json.loads(creds.read_text());stats={'information':0,'profiles':0,'create':0,'pull':0,'renew':0,'unsubscribe':0,'auth_reject':0};last_version=-1;lock=threading.Lock()
def state():
 try:return json.loads((ROOT/'camera-state.json').read_text())
 except FileNotFoundError:return {'online':True,'motion':False,'version':0}
def now(delta=0):return (datetime.datetime.now(datetime.timezone.utc)+datetime.timedelta(seconds=delta)).isoformat().replace('+00:00','Z')
class Handler(BaseHTTPRequestHandler):
 def log_message(self,*args):pass
 def do_POST(self):
  global last_version
  raw=self.rfile.read(min(int(self.headers.get('Content-Length',0)),524288))
  try:
   root=ET.fromstring(raw);v=lambda n:next((e.text or '' for e in root.iter() if e.tag.rsplit('}',1)[-1]==n),'')
   expected=base64.b64encode(hashlib.sha1(base64.b64decode(v('Nonce'))+v('Created').encode()+C['password'].encode()).digest()).decode()
   good=v('Username')==C['username'] and secrets.compare_digest(v('Password'),expected)
  except Exception:good=False
  if not good:
   stats['auth_reject']+=1;self.send_response(401);self.end_headers();return
  current=state()
  if not current.get('online',True):self.send_response(503);self.end_headers();return
  action=self.headers.get('Content-Type','');body='';base='http://host.docker.internal:59486'
  if 'GetDeviceInformation' in action:
   stats['information']+=1;body='<GetDeviceInformationResponse xmlns="http://www.onvif.org/ver10/device/wsdl"><Manufacturer>ThingsPanel Synthetic</Manufacturer><Model>ONVIF-SIMULATOR-NOT-HARDWARE</Model><FirmwareVersion>fixture-1</FirmwareVersion><SerialNumber>ONVIF-ACCEPTANCE-20261229</SerialNumber><HardwareId>synthetic</HardwareId></GetDeviceInformationResponse>'
  elif 'GetServices' in action:
   body='<GetServicesResponse xmlns="http://www.onvif.org/ver10/device/wsdl"><Service><Namespace>http://www.onvif.org/ver10/media/wsdl</Namespace><XAddr>'+base+'/media</XAddr></Service><Service><Namespace>http://www.onvif.org/ver10/events/wsdl</Namespace><XAddr>'+base+'/events</XAddr></Service></GetServicesResponse>'
  elif 'GetProfiles' in action:
   stats['profiles']+=1;body='<GetProfilesResponse xmlns="http://www.onvif.org/ver10/media/wsdl">'+''.join('<Profiles token="'+p+'"><Name>'+p+'</Name><VideoEncoderConfiguration><Resolution><Width>640</Width><Height>360</Height></Resolution></VideoEncoderConfiguration></Profiles>' for p in ['main','sub'])+'</GetProfilesResponse>'
  elif 'GetStreamUri' in action:
   suffix='testcam-sub' if v('ProfileToken')=='sub' else 'testcam';body='<GetStreamUriResponse xmlns="http://www.onvif.org/ver10/media/wsdl"><MediaUri><Uri>rtsp://host.docker.internal:59485/'+suffix+'</Uri><InvalidAfterConnect>false</InvalidAfterConnect><InvalidAfterReboot>false</InvalidAfterReboot><Timeout>PT60S</Timeout></MediaUri></GetStreamUriResponse>'
  elif 'CreatePullPointSubscription' in action:
   stats['create']+=1;last_version=-1;body='<CreatePullPointSubscriptionResponse xmlns="http://www.onvif.org/ver10/events/wsdl"><SubscriptionReference><Address xmlns="http://www.w3.org/2005/08/addressing">'+base+'/pull</Address><ReferenceParameters xmlns="http://www.w3.org/2005/08/addressing"><SubscriptionID xmlns="urn:tp:fixture">local-simulator-only</SubscriptionID></ReferenceParameters></SubscriptionReference><CurrentTime>'+now()+'</CurrentTime><TerminationTime>'+now(35)+'</TerminationTime></CreatePullPointSubscriptionResponse>'
  elif 'PullMessages' in action:
   stats['pull']+=1;event=''
   with lock:
    if current.get('version',0)!=last_version:
     last_version=current.get('version',0);active='true' if current.get('motion') else 'false'
     event='<NotificationMessage xmlns="http://docs.oasis-open.org/wsn/b-2"><Topic>tns1:RuleEngine/CellMotionDetector/Motion</Topic><Message><Message xmlns="http://www.onvif.org/ver10/schema" UtcTime="'+now()+'" PropertyOperation="Changed"><Data><SimpleItem Name="IsMotion" Value="'+active+'"/></Data></Message></Message></NotificationMessage>'
   body='<PullMessagesResponse xmlns="http://www.onvif.org/ver10/events/wsdl"><CurrentTime>'+now()+'</CurrentTime><TerminationTime>'+now(35)+'</TerminationTime>'+event+'</PullMessagesResponse>'
  elif 'Renew' in action:
   stats['renew']+=1;body='<RenewResponse xmlns="http://docs.oasis-open.org/wsn/b-2"><CurrentTime>'+now()+'</CurrentTime><TerminationTime>'+now(35)+'</TerminationTime></RenewResponse>'
  elif 'Unsubscribe' in action:stats['unsubscribe']+=1;body='<UnsubscribeResponse xmlns="http://docs.oasis-open.org/wsn/b-2"/>'
  else:self.send_response(400);self.end_headers();return
  (ROOT/'camera-stats.json').write_text(json.dumps(stats))
  payload=('<s:Envelope xmlns:s="http://www.w3.org/2003/05/soap-envelope"><s:Body>'+body+'</s:Body></s:Envelope>').encode();self.send_response(200);self.send_header('Content-Type','application/soap+xml');self.send_header('Content-Length',str(len(payload)));self.end_headers();self.wfile.write(payload)
server=ThreadingHTTPServer(('127.0.0.1',59486),Handler)
print('authorized synthetic ONVIF fixture listening on loopback',flush=True)
server.serve_forever()
