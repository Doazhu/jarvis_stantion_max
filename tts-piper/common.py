"""Small helpers shared by the HTTP process and the isolated Piper worker."""
import hashlib
import json
import math
from pathlib import Path
import struct
import os

DIR=Path(__file__).resolve().parent
BASE=Path('/pbench')
RUNTIME=DIR/'run'

def ensure(ok, reason):
    if not ok:
        raise ValueError(reason)

def metric(path, name):
    with open(path,'r',encoding='ascii',errors='ignore') as f:
        for l in f:
            if l.startswith(name+':'):
                return int(l.split()[1])
    raise ValueError('proc')

def mem():
    return metric('/proc/meminfo','MemAvailable')/1024

def rss():
    return metric('/proc/self/status','VmRSS')/1024

def digest(path):
    h=hashlib.sha256()
    with path.open('rb') as f:
        for block in iter(lambda:f.read(1<<18), b''):
            h.update(block)
    return h.hexdigest()

def validate(c):
    ensure(c['voice'] in ('puriso','dmitri'),'voice')
    m=c['models'][c['voice']]
    import re
    ensure(isinstance(m['path'],str) and not Path(m['path']).is_absolute() and '..' not in Path(m['path']).parts and m['path'].endswith('.onnx'),'model_path')
    for k in ('sha256','config_sha256'):
        ensure(re.fullmatch('[a-f0-9]{64}',m[k]),'digest')
    bounds={'threads':(1,4),'max_chars':(1,360),'sentence_silence_ms':(0,400),
      'keep_leading_ms':(20,100),'max_audio_s':(1,40),'min_start_mib':(950,3000),
      'soft_stop_mib':(460,900),'min_available_mib':(420,600),'worker_max_rss_mib':(220,320)}
    for k,(lo,hi) in bounds.items():
        ensure(type(c[k]) is int and lo<=c[k]<=hi,k)
    for k,(lo,hi) in {'length_scale':(.8,1.4),'noise_scale':(0,1.2),'noise_w':(0,1.2),
                      'volume':(.1,.9),'timeout_s':(4.,6.)}.items():
        ensure(type(c[k]) in (int,float) and math.isfinite(c[k]) and lo<=c[k]<=hi,k)
    ensure(c['min_available_mib']<c['soft_stop_mib']<c['min_start_mib'],'threshold')
    ensure(type(c['trim_leading_silence']) is bool and c['port']==18095,'loopback')
    return c

def config():
    return validate(json.loads((DIR/'voice.json').read_bytes()))

def atomic(path,s):
    p=path.with_name(path.name+'.tmp')
    fd=os.open(str(p),os.O_WRONLY|os.O_CREAT|os.O_EXCL,0o600)
    with os.fdopen(fd,'w') as f:
        f.write(s);f.flush();os.fsync(f.fileno())
    os.replace(p,path)

def verify_pcm(b,max_sec):
    ensure(len(b)>44 and len(b)<=44+44100*max_sec,'wav_length')
    header=struct.unpack('<4sI4s4sIHHIIHH4sI', b[:44])
    ensure(header==(b'RIFF',len(b)-8,b'WAVE',b'fmt ',16,1,1,22050,44100,2,16,b'data',len(b)-44)
           and len(b)%2==0,'wav_header')
    return (len(b)-44)/44100

def safe_text(v, limit):
    ensure(type(v) is str and 0<len(v)<=limit,'length')
    ensure(all(ch.isprintable() or ch in '\n\r\t' for ch in v),'input')
    v=' '.join(v.split())
    ensure(any(ch.isalnum() for ch in v) and '[[' not in v and ']]' not in v,'syntax')
    return v
