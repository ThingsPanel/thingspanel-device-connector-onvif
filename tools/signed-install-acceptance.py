#!/usr/bin/env python3
"""Private localtest Agent control; never invokes a shared Agent or prints tokens.
Usage: signed-install-acceptance.py catalog|install|status|revoke|retire
Requires .work-sign prepared by acceptance setup and real runtime token in .work-real.
"""
import json,pathlib,sys,subprocess
ROOT=pathlib.Path(__file__).resolve().parents[1]
CANDIDATE='--v011' in sys.argv
if CANDIDATE:sys.argv.remove('--v011')
WORK=ROOT/('.work-sign-v011' if CANDIDATE else '.work-sign')
AGENT='tp-onvif-localtest-agent-v011' if CANDIDATE else 'tp-onvif-localtest-agent'
base={'instance':'onvif.onvif-acceptance-20261229','generation':1,'request_key':'onvif-acceptance-v011-g1' if CANDIDATE else 'onvif-acceptance-g1'}
def post(path,payload):
 requestfile=WORK/'request.private.json';requestfile.write_text(json.dumps(payload));requestfile.chmod(0o600)
 try:
  r=subprocess.run(['docker','exec',AGENT,'/work/agentcall',path,'/work/request.private.json'],capture_output=True,text=True,timeout=70)
 finally:
  requestfile.unlink(missing_ok=True)
 if not r.stdout.strip():raise RuntimeError('Private acceptance Agent unavailable')
 data=json.loads(r.stdout)
 if r.returncode!=0:
  (WORK/('receipt-'+path+'-rejected.json')).write_text(json.dumps(data,ensure_ascii=False,indent=2))
  raise RuntimeError('Agent '+path+' rejected: '+data.get('error',''))
 (WORK/('receipt-'+path+'.json')).write_text(json.dumps(data,ensure_ascii=False,indent=2))
 return data
operation=sys.argv[1]
if operation=='install':
 result={'catalog':post('catalog',{})}
 result['accept']=post('accept-generation',base)
 payload=dict(base,profile='onvif',identity_token=(ROOT/'.work-real/runtime-token.private').read_text())
 result['prepare']=post('prepare',payload)
 result['grant']=post('grant',dict(base,grant_id='onvif-localtest-grant-g1',ttl_seconds=3600))
 result['activate']=post('activate',base)
elif operation=='catalog':result=post('catalog',{})
elif operation=='status':result=post('status',base)
elif operation=='activate-retry':result=post('activate',base)
elif operation=='revoke':result=post('revoke',dict(base,reason='localtest acceptance completed'))
elif operation=='supersede-for-retire':result=post('accept-generation',dict(base,generation=2))
elif operation=='retire':result=post('retire',base)
else:raise SystemExit('unknown operation')
(WORK/('receipt-'+operation+'.json')).write_text(json.dumps(result,ensure_ascii=False,indent=2));print(json.dumps(result,ensure_ascii=False))
