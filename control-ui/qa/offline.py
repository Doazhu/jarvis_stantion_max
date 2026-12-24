import subprocess as sp,os,secrets,pathlib,sys,re
d=pathlib.Path(os.environ['J'])/'tmp'
secret=secrets.token_urlsafe(28)
p=sp.Popen([d/'uitest','-test.run=^TestPreview$','-test.timeout=170s'],cwd=d.parent/'src',stdin=sp.PIPE,stdout=sp.PIPE,stderr=sp.DEVNULL,env={**os.environ,'JC_PREVIEW':'1','JC_EPHEMERAL':secret}, text=True)
try:
 row=p.stdout.readline().strip()
 if not re.fullmatch('offline 127[.]0[.]0[.]1:[0-9]+',row):sys.exit("preview startup failed")
 q=sp.run([d/'webKit',row.split()[1],'fixture',*sys.argv[1:]],input=secret,text=True,stderr=sp.DEVNULL,timeout=162)
 sys.exit(q.returncode)
finally:
 p.communicate('stop\n',timeout=6)

