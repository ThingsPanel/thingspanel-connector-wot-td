import json,sys,time
from urllib.request import urlopen
from urllib.parse import urlencode
phase=sys.argv[1]
for i in range(60):
    try:
        with urlopen('http://wot-td:9001/health',timeout=2) as r:
            if json.load(r)['serviceIdentifier']=='wot-td':break
    except OSError:time.sleep(.5)
else:raise RuntimeError('connector not ready')
hosts={'ready':'http://172.31.223.10:8080/td','recovered':'http://172.31.223.10:8080/td','denied':'http://172.31.223.11:8080/td','plaintext':'http://172.31.223.10:8080/td','untrusted':'https://172.31.223.10:8443/td'}
v={'base_url':hosts[phase]}
if phase in ('plaintext','untrusted'):v['api_key']='synthetic-token'
q=urlencode({'voucher':json.dumps(v),'page':1,'page_size':10})
with urlopen('http://wot-td:9001/api/v1/plugin/device/list?'+q,timeout=25) as r:obj=json.load(r)
if phase in ('denied','plaintext','untrusted'):
    assert obj.get('code')!=200
    print('PASS',phase,'rejected')
    sys.exit(0)
assert obj.get('code')==200,obj.get('code')
d=obj['data'];assert d['total']==3 and len(d['list'])==3,d
items={}
for item in d['list']:
    pc=json.loads(item['protocol_config']);data=json.loads(item['additional_info'])
    items[pc['metric']]=[pc['device_number'],data['value']]
assert set(items)=={'bBoth','cFlag','fFallback'},items
assert type(items['bBoth'][1]) in (int,float) and items['bBoth'][1]==0 and items['cFlag'][1] is False and items['fFallback'][1]==17.25,items
import pathlib
p=pathlib.Path('/lab/identity.json')
if phase=='ready':p.write_text(json.dumps(items))
else:assert json.loads(p.read_text())==items
print('PASS',phase,'ordinary reads, bounded SSE fallback, zero/false, stable IDs, redirect/cross-origin omitted')
