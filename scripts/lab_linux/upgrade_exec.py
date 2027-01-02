"""Isolated systemd upgrade rehearsal on a disposable Apple Silicon Debian guest."""
import os
from pathlib import Path
import secrets
import subprocess as sp
import sys
import tempfile

import lab

ROOT = Path(__file__).resolve().parents[2]
GUEST = r'''
set -eu
test ! -d /etc/hopaxis
test ! -e /etc/systemd/system/hopaxis-node.service
test -z "$(ip route show default)"
test -z "$(ip -6 route show default)"
cd /root
install -m755 base /usr/local/bin/hopaxis
install -d -m700 /etc/hopaxis
mkdir -p /var/lib/private/hopaxis/node
chmod 700 /var/lib/private/hopaxis/node
ln -s ../private/hopaxis/node /var/lib/hopaxis/node 2>/dev/null ||
 { mkdir -p /var/lib/hopaxis; ln -s ../private/hopaxis/node /var/lib/hopaxis/node; }
d=/var/lib/private/hopaxis/node
mount -o bind "$d" "$d"
mount -o remount,bind,nodev,nosuid,noexec "$d"
ssh-keygen -q -t ed25519 -N '' -f /root/testkey
cat testkey.pub >>/root/.ssh/authorized_keys
pin=$(ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub | awk '{print $2}')
echo '{"hosts":[{"node":"n","host":"127.0.0.1","id":"local","user":"root","port":22,"fingerprint":"'"$pin"'"}]}' >/root/grants.json
chmod 600 /root/grants.json
(umask 077; python3 -c 'import secrets; print(secrets.token_urlsafe(24))' >/root/qa-password)
systemd-run -q --unit=qa-controller -p 'Environment=HOPAXIS_AUTO_CHECK=0 HOPAXIS_MIRROR_ONLY=1' /root/next controller --listen 127.0.0.1:39112 --data /root/qa --profile full --ssh-targets /root/grants.json --unattended-setup --password-file /root/qa-password
python3 - <<'PY'
import json,os,time,ssl,urllib.request as w,subprocess as sp,hashlib
from pathlib import Path
os.umask(0o077)
base='https://127.0.0.1:39112'
def wait(fn):
 until=time.monotonic()+52
 while time.monotonic()<until:
  if v:=fn(): return v
  time.sleep(.25)
 raise RuntimeError('guest timeout')
def api(p='state',data=None,code=200):
 req=w.Request(base+'/api/v2/'+p,None if data is None else json.dumps(data).encode(),{'Content-Type':'application/json','Origin':base})
 try:
  with client.open(req,timeout=78) as res:
   raw=res.read();assert res.status==code
   return json.loads(raw) if raw else None
 except w.HTTPError as exc:
  if exc.code!=code:raise RuntimeError(p,exc.code,exc.read().decode()[:125]) from None
  return None
wait(lambda:Path('/root/qa/.node-packages/.hopaxis-node-cache-v1').exists() and Path('/root/qa/controller-ca.pem').is_file())
client=w.build_opener(w.ProxyHandler({}),w.HTTPCookieProcessor(),w.HTTPSHandler(context=ssl.create_default_context(cafile='/root/qa/controller-ca.pem')))
pwd=Path('/root/qa-password').read_text().strip()
api('login',dict(password=pwd))
assert not api('setup/status')['defaults']['required']
v=api('plans',dict(revision=0,catalog=dict(nodes=[dict(id='n',address='127.0.0.1',pool='23000-23005')])))
api('plans/'+v['id']+'/apply',{})
e=api('nodes/n/enroll',{})
Path('/etc/hopaxis/enrollment-token').write_text(e['token'])
Path('/etc/hopaxis/node.env').write_text(f"HOPAXIS_NODE_ID=n\nHOPAXIS_CONTROLLER={base}\nHOPAXIS_FINGERPRINT={e['fingerprint']}\nHOPAXIS_PACKAGE_DIR=/opt/versions\n")
def node():
 n=api()['nodes'][0]
 return n if n.get('online') and 'updates-v1' in n.get('drivers',[]) else None
def state():
 wait(node)
 return api('maintenance/preflight/n')
def task():
 api('maintenance',dict(action='upgrade',version='v2.18.1',nodes=['n']))
 def complete():
  j=api('maintenance')[0]
  return j if j['status']!='pending' else None
 return wait(complete)
orig=Path('unit').read_text()
unit=Path('/etc/systemd/system/hopaxis-node.service')
def start(text):
 unit.write_text(text)
 sp.run(['systemctl','daemon-reload'],check=True)
 sp.run(['systemctl','restart','hopaxis-node'],check=True)
 wait(node)
start(orig.replace('ExecPaths=-/var/lib/private/hopaxis/node',''))
wait(lambda:state()['state']=='noexec')
failed=task()
assert failed['status']=='failed' and 'noexec' in failed['result'],failed['status']
assert not Path('/var/lib/private/hopaxis/node/update-cache').exists()
print('PASS noexec in the Node namespace rejected before any transfer',flush=True)
v=state()
assert v['targets'][0]['id']=='local'
cmd=v['command']
assert e['token'] not in cmd
payload=dict(credentials={'host':{'private_key':Path('testkey').read_text()}},target='local',confirm=True,password=pwd,review=v['review'])
api('maintenance/preflight/n',{**payload,'review':'expired'},409)
ans=api('maintenance/preflight/n',payload)
assert '修复完成' in ans['result'],ans
wait(lambda:state()['state']=='ok')
assert '无需修复' in sp.check_output(['sh','-c',cmd]).decode()
print('PASS pinned SSH, scoped drop-in, fresh heartbeat, idempotent terminal check',flush=True)
sp.run(['systemctl','stop','hopaxis-node'],check=True)
Path('/etc/systemd/system/hopaxis-node.service.d/90-hopaxis-node-exec.conf').unlink()
sp.run(['install','-m755','base','/usr/local/bin/hopaxis'],check=True)
start(orig)
wait(lambda:state()['state']=='ok' and node()['version']=='v2.10.0')
folder=Path('/opt/versions/v2.18.1')
folder.mkdir(parents=True)
os.chmod('/opt/versions',0o755)
os.chmod(folder,0o755)
sp.run(['install','-m644','next',folder/'hopaxis-linux-arm64'],check=True)
(folder/'SHA256SUMS').write_text(hashlib.sha256(Path('next').read_bytes()).hexdigest()+'  hopaxis-linux-arm64\n')
os.chmod(folder/'SHA256SUMS',0o644)
cache=Path('/var/lib/private/hopaxis/node/update-cache/v2.18.1')
if os.environ.get('QA_CACHE'):
 # Seed an authenticated cache from inside the service's private mount as
 # the actual service user, without altering ownership on the host.
 sp.run(['systemctl','stop','hopaxis-node'],check=True)
 env=Path('/etc/hopaxis/node.env')
 pin=hashlib.sha256((folder/'SHA256SUMS').read_bytes()).hexdigest()
 env.write_text(env.read_text().replace('HOPAXIS_PACKAGE_DIR=/opt/versions','HOPAXIS_SUMS_SHA256='+pin))
 prep=Path('/etc/systemd/system/hopaxis-node.service.d/qa-fixture.conf')
 prep.write_text('[Service]\nExecStartPre=/usr/bin/install -d -m700 /var/lib/hopaxis/node/update-cache/v2.18.1\nExecStartPre=/usr/bin/install -m600 /opt/versions/v2.18.1/SHA256SUMS /opt/versions/v2.18.1/hopaxis-linux-arm64 /var/lib/hopaxis/node/update-cache/v2.18.1/\n')
 start(orig)
 wait(lambda:state()['state']=='ok' and node()['version']=='v2.10.0')
 assert (cache/'hopaxis-linux-arm64').is_file()
 prep.unlink()
 sp.run(['systemctl','daemon-reload'],check=True)
result=task()
assert result['status']=='succeeded',result['result']
assert node()['version']=='v2.18.1'
if os.environ.get('QA_CACHE'):
 wait(lambda:not cache.exists())
 assert (folder/'hopaxis-linux-arm64').is_file()
 assert Path('/var/lib/private/hopaxis/node/hopaxis-v2.18.1').is_file()
 assert Path('/usr/local/bin/hopaxis').is_file()
 assert node()['update']['previous']=='v2.10.0'
 assert not list(cache.parent.parent.glob('.download-*'))
 print('PASS private cache removed after confirmed switch, working and previous versions retained',flush=True)
assert 'noexec' in sp.check_output(['findmnt','--target','/var/lib/private/hopaxis/node','-no','VFS-OPTIONS']).decode()
print('PASS stock unit allowed upgrade and preserved noexec outside the unit',flush=True)
PY
'''


def main():
    if sys.platform != "darwin" or os.uname().machine != "arm64":
        raise SystemExit("Requires the isolated Debian lab on Apple Silicon.")
    name = "exec-" + secrets.token_hex(5)
    vm = lab.VMS / name
    with tempfile.TemporaryDirectory() as tmp:
        for target, version in (("base", "v2.10.0"), ("next", "v2.18.1")):
            sp.run(["go","build","-p","2","-trimpath","-ldflags=-X main.version="+version,
                    "-o",str(Path(tmp)/target),"./cmd/hopaxis"],cwd=ROOT,check=True,
                   env=dict(os.environ,GOOS="linux",GOARCH="arm64",CGO_ENABLED="0"))
        try:
            sp.run([sys.executable,"-B",lab.__file__,"create",name,"--memory","1200"],check=True,stdout=sp.DEVNULL)
            for f in ("base","next"):
                with open(Path(tmp)/f,"rb") as body:
                    lab.remote(vm,"cat >/root/"+f+" && chmod 755 /root/"+f,stdin=body)
            lab.remote(vm,"cat >/root/unit",input=(ROOT/"deploy/systemd/hopaxis-node.service").read_bytes())
            env='QA_CACHE=1 ' if '--cached' in sys.argv else ''
            lab.remote(vm,env+"/bin/bash -se",input=GUEST.encode(),timeout=190)
        finally:
            if (vm/"instance.json").exists():
                sp.run([sys.executable,"-B",lab.__file__,"destroy",name,"--force"],check=True)


if __name__=="__main__":
    main()
