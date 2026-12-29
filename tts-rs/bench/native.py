from run import out, config, snap, st, texts, time, sys, json, subprocess, env, warm, script, summarize, os
import hashlib
import struct
from pathlib import Path

root=script.parents[1]
site=Path(sys.executable).parent.parent / "lib" / f"python{sys.version_info.major}.{sys.version_info.minor}" / "site-packages"
def setup(mode):
    arm=mode.startswith("qemu")
    cfg=config.copy()
    path=out/{"mapped":"model.ort","qemu-ort":"model.ort","rust8":"int8.onnx"}.get(mode,"model.onnx")
    cfg["models"]={"dmitri":dict(path=path.name,sha256=hashlib.sha256(path.read_bytes()).hexdigest(),
                   config_sha256=hashlib.sha256(Path(str(path)+".json").read_bytes()).hexdigest())}
    if arm:
        cfg["threads"]=1
    (out/"voice.json").write_text(json.dumps(cfg))
    ort=out/"arm" if arm else site
    es=out/("es-arm" if arm else "es-x64")/"src/libespeak-ng/libespeak-ng.so.1"
    e=dict(env,PIPER_BASE=str(out),ESPEAK_DATA=str(site/"piper_tts/espeak-ng-data"),
           ESPEAK_LIB=str(es),ORT_DYLIB_PATH=str(ort/"onnxruntime/capi/libonnxruntime.so.1.32.0"))
    if arm:
        cmd=["qemu-aarch64","-L","/usr/aarch64-linux-gnu",str(root/"target/aarch64-unknown-linux-gnu/release/tts-rs")]
    else:
        cmd=[str(root/"target/release/tts-rs")]
    return cmd,e

def phones():
    from piper_tts import PiperConfig,PiperVoice
    cmd,e=setup("rust")
    pc=PiperConfig.from_dict(json.loads((out/"model.onnx.json").read_bytes()))
    py=PiperVoice(session=None,config=pc,download_dir=out)
    s=subprocess.check_output(cmd+["--phones"],cwd=out,env=e,input="".join(q+"\n" for q in texts),text=True)
    rows=[]
    for text,line in zip(texts,s.splitlines(),strict=True):
        p=py.phonemize(text)
        expected=[p,[py.phonemes_to_ids(seq) for seq in p]]
        actual=json.loads(line)
        rows.append(dict(phones_equal=actual[0]==expected[0],ids_equal=actual[1]==expected[1],
                         sha256=hashlib.sha256(line.encode()).hexdigest()))
        if actual!=expected:
            print(text,expected[0],actual[0])
    print(sum(r["phones_equal"] and r["ids_equal"] for r in rows),len(rows))
    (out/"phones.json").write_text(json.dumps(rows))

def bench(mode):
    cmd,e=setup(mode)
    arm=mode.startswith("qemu")
    with subprocess.Popen(cmd+["--worker"],cwd=out,env=e,stdin=subprocess.PIPE,stdout=subprocess.PIPE) as p:
        def recv():
            return struct.unpack("!II",p.stdout.read(8))
        def gen(q):
            p.stdin.write((q+"\n").encode())
            p.stdin.flush()
            total=0
            while True:
                n,m=recv()
                if not n:
                    break
                assert n%2==0 and len(p.stdout.read(n))==n
                total+=n
                trim=m
            return dict(ms=m/1000,audio_ms=total/44.1,trim_ms=trim/22.05,rss=snap(p.pid)["VmRSS"] if not arm else None)
        assert recv()==(0,p.pid)
        if arm:
            r=gen("Готово.")
            print(mode,r["audio_ms"])
            (out/f"{mode}.json").write_text(json.dumps(dict(valid_frame=r["audio_ms"]>0,samples=round(r["audio_ms"]*22.05))))
        else:
            gen(warm)
            start=snap(p.pid)
            rows=[gen(q) for q in texts*int(os.getenv("REPEATS","5"))]
            summarize(mode,start,snap(p.pid),rows)
        p.stdin.close()
        assert p.wait(timeout=10)==0

if __name__=="__main__":
    for mode in sys.argv[1:]:
        if mode=="phones":
            phones()
        else:
            bench(mode)
