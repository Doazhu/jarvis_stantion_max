"""One ONNX session. Audio and input exist only in RAM."""
import sys, os, io, time, struct, logging, json, wave
from pathlib import Path
sys.path.insert(0,str(Path(__file__).resolve().parent))
from common import BASE, DIR, RUNTIME, config, mem, rss, digest, ensure, safe_text, verify_pcm

def send(meta,wav=b''):
    raw=json.dumps(meta,separators=(',',':'),allow_nan=False).encode()
    o=sys.stdout.buffer
    o.write(struct.pack('!II',len(raw),len(wav)))
    o.write(raw)
    if wav:o.write(wav)
    o.flush()

def load(c):
    ensure(mem()>=c['min_start_mib']-75,'memory')
    spec=c['models'][c['voice']]
    model=(BASE/spec['path']).resolve()
    cfg=Path(str(model)+'.json')
    ensure(model.is_relative_to(BASE.resolve()) and not cfg.is_symlink(),'model_path')
    ensure(digest(model)==spec['sha256'] and digest(cfg)==spec['config_sha256'],'model_hash')
    sys.path.insert(0,str(BASE/'site'))
    import onnxruntime as ort
    from piper_tts import PiperVoice,PiperConfig,SynthesisConfig
    from importlib.metadata import version
    import numpy as np
    ensure(version('piper-tts')=='1.9.2','piper_version')
    pc=PiperConfig.from_dict(json.loads(cfg.read_bytes()))
    ensure(pc.sample_rate==22050 and pc.num_speakers==1 and pc.num_symbols==256 and
           pc.espeak_voice=='ru' and pc.phoneme_type.value=='espeak' and pc.hop_length==256,'model')
    ensure(all(s and ids and all(type(i) is int and 0<=i<pc.num_symbols for i in ids)
               for s,ids in pc.phoneme_id_map.items()),'ids')
    opt=ort.SessionOptions()
    opt.intra_op_num_threads=c['threads']
    opt.inter_op_num_threads=1
    opt.enable_cpu_mem_arena=False
    opt.enable_mem_pattern=False
    opt.execution_mode=ort.ExecutionMode.ORT_SEQUENTIAL
    opt.add_session_config_entry('session.intra_op.allow_spinning','0')
    opt.add_session_config_entry('session.inter_op.allow_spinning','0')
    opt.log_severity_level=4
    ort.set_seed(2357)
    ensure(mem()>c['soft_stop_mib']+120,'mem_load')
    sess=ort.InferenceSession(str(model),sess_options=opt,providers=['CPUExecutionProvider'])
    ensure({x.name:(x.type,len(x.shape)) for x in sess.get_inputs()}==
           {'input':('tensor(int64)',2),'input_lengths':('tensor(int64)',1),'scales':('tensor(float)',1)}
           and next(x for x in sess.get_inputs() if x.name=='scales').shape==[3]
           and [(x.name,x.type) for x in sess.get_outputs()]==[('output','tensor(float)')],'model_io')
    v=PiperVoice(session=sess,config=pc,download_dir=RUNTIME/'tmp')
    sc=SynthesisConfig(sentence_silence=c['sentence_silence_ms']/1000,
        length_scale=c['length_scale'],noise_scale=c['noise_scale'],noise_w_scale=c['noise_w'],
        volume=c['volume'],normalize_audio=True)
    def generate(text):
        t=time.monotonic()
        with io.BytesIO() as tmp:
            with wave.open(tmp,'wb') as w:v.synthesize_wav(text,w,syn_config=sc)
            data=tmp.getvalue()
        verify_pcm(data,c['max_audio_s'])
        samples=np.frombuffer(data,dtype='<i2',offset=44)
        nz=np.flatnonzero((samples>40)|(samples< -40))
        ensure(nz.size>100 and -32768<int(samples.min())< -50 and 50<int(samples.max())<32767,'silence')
        remove=0
        if c['trim_leading_silence']:
            remove=max(0,min(int(nz[0])-round(22.05*c['keep_leading_ms']),round(22050*.30)))
        if remove:
            with io.BytesIO() as tmp:
                with wave.open(tmp,'wb') as w:
                    w.setparams((1,2,22050,0,'NONE','not compressed'))
                    w.writeframes(samples[remove:].tobytes())
                data=tmp.getvalue()
        seconds=verify_pcm(data,c['max_audio_s'])
        elapsed=time.monotonic()-t
        return {'ok':True,'gen_ms':round(1000*elapsed,2),'audio_ms':round(1000*seconds,2),
                'trim_ms':round(remove*1000/22050,2),'rtf':round(elapsed/seconds,5)}, data
    return generate

def main():
    os.umask(0o077);logging.disable(logging.CRITICAL);os.nice(5)
    def offline(event,args):
        if event in ('socket.connect','socket.getaddrinfo','socket.sendto','socket.bind','subprocess.Popen'):
            raise PermissionError()
    sys.addaudithook(offline)
    c=config()
    gen=load(c)
    send({'ready':True,'pid':os.getpid()})
    while True:
        line=sys.stdin.buffer.readline(4097)
        if not line:break
        if len(line)>4096 or not line.endswith(b'\n'):break
        if mem()<c['soft_stop_mib'] or rss()>c['worker_max_rss_mib']:
            send({'ok':False,'reason':'memory'});break
        try:
            q=safe_text(json.loads(line),c['max_chars'])
            meta,wav=gen(q)
            send(meta,wav);del meta,wav,q
        except Exception:
            send({'ok':False,'reason':'synthesis'})
if __name__=='__main__':
    try:main()
    except Exception:
        try:send({'ok':False,'reason':'worker'})
        except Exception:pass
        sys.exit(1)
