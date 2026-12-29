from run import base, out, snap, st, texts, time, sys, json, subprocess, env
import hashlib
import shutil

def prepare():
    import onnxruntime as ort
    from onnxruntime.quantization import quantize_dynamic, QuantType
    path = out/"model.onnx"
    opt = ort.SessionOptions()
    opt.optimized_model_filepath = str(out/"model.ort")
    opt.graph_optimization_level = ort.GraphOptimizationLevel.ORT_ENABLE_EXTENDED
    ort.InferenceSession(str(path), opt, providers=["CPUExecutionProvider"])
    for name in ["model.ort","int8.onnx"]:
        shutil.copyfile(str(path)+".json", out/(name+".json"))
    quantize_dynamic(str(path), str(out/"int8.onnx"), weight_type=QuantType.QUInt8,
                     op_types_to_quantize=["Conv","MatMul","Gemm"])

def extras():
    import onnx
    from onnxruntime.tools.ort_format_model.utils import create_config_from_models
    create_config_from_models([out/"model.ort"],out/"operators.config",False)
    model=onnx.load(out/"model.onnx")
    cfg=json.loads((out/"model.onnx.json").read_bytes())
    onnx.helper.set_model_props(model,dict(model_type="vits",comment="piper",language="Russian",voice="ru",
          version="1",has_espeak="1",has_g2pw="0",n_speakers="1",sample_rate="22050"))
    onnx.save(model,out/"sherpa.onnx")
    (out/"tokens.txt").write_text("".join(f"{p} {v[0]}\n" for p,v in cfg["phoneme_id_map"].items() if len(p)==1 and p!="\n"))

def sherpa():
    import sherpa_onnx as s
    from run import warm, summarize
    from native import setup
    cmd,e=setup("rust")
    lines=subprocess.check_output(cmd+["--phones"],cwd=out,env=e,input="".join(q+"\n" for q in [warm]+texts),text=True)
    tokens=[[list("".join(seq)) for seq in json.loads(line)[0]] for line in lines.splitlines()]
    pre=snap()
    v=s.OfflineTtsVitsModelConfig(model=str(out/"sherpa.onnx"),tokens=str(out/"tokens.txt"))
    engine=s.OfflineTts(s.OfflineTtsConfig(model=s.OfflineTtsModelConfig(vits=v,num_threads=4)))
    cfg=s.GenerationConfig()
    cfg.tokens=tokens[0]
    engine.generate("",cfg)
    after=snap()
    rows=[]
    for q in tokens[1:]:
        cfg.tokens=q
        start=time.monotonic()
        audio=engine.generate("",cfg)
        elapsed=(time.monotonic()-start)*1000
        rows.append(dict(ms=elapsed,audio_ms=1000*len(audio.samples)/audio.sample_rate))
        del audio
    summarize("sherpa",after,snap()|{"pre_kib":pre["Rss"]},rows)

def quality():
    import numpy as np
    import wave
    from scipy.signal import welch
    def metrics(m, i):
        with wave.open(str(out/f"{m}-{i}.wav"),"rb") as w:
            x=np.frombuffer(w.readframes(w.getnframes()),"<i2").astype(float)/32768
        f,p=welch(x,22050,nperseg=1024,noverlap=768)
        return dict(duration=len(x)/22050, rms=float(np.sqrt(np.mean(x*x))),
                    clipped=int((abs(x)>=32767/32768).sum())),10*np.log10(np.maximum(p,1e-12))
    rows=[]
    for i in range(len(texts)):
        a,p=metrics("py",i)
        b,q=metrics("int8",i)
        rows.append(dict(fp32=a,int8=b,lsd_db=float(np.sqrt(np.mean((p-q)**2))),
                         abs_duration_percent=abs(b["duration"]/a["duration"]-1)*100))
    print("LSD, abs duration %",*[st.mean(r[k] for r in rows) for k in ("lsd_db","abs_duration_percent")])
    (out/"quality.json").write_text(json.dumps(rows))

def imports():
    result = dict(std=snap()["Rss"])
    import numpy
    result["numpy"]=snap()["Rss"]
    import onnxruntime
    result["ort"]=snap()["Rss"]
    import piper_tts
    result["piper"]=snap()["Rss"]
    from pathlib import Path
    sections = {}
    for l in Path("/proc/self/smaps").read_text().splitlines():
        if "-" in l.split()[0]:
            name=l.split()[-1]
        if l.startswith("Rss:") and "openblas" in name.lower():
            sections[name]=sections.get(name,0)+int(l.split()[1])
    result["openblas_kib"]=sum(sections.values())
    print(result)
    (out/"imports.json").write_text(json.dumps(result))

def features(mode):
    import numpy as np
    import wave
    import sherpa_onnx as s
    with wave.open(str(out/"py-3.wav"), "rb") as w:
        raw=np.frombuffer(w.readframes(w.getnframes()),"<i2").astype(float)/32768
    x=np.interp(np.arange(16000)*22050/16000,np.arange(len(raw)),raw).astype(np.float32)
    inputs=[x,np.zeros_like(x),np.random.default_rng(2357).normal(0,.01,16000).astype(np.float32)]
    path=out/("silero_vad.onnx" if mode=="silero" else "wespeaker_en_voxceleb_resnet34.onnx")
    r=dict(bytes=path.stat().st_size,sha256=hashlib.sha256(path.read_bytes()).hexdigest(),
           version=s.__version__)
    r["before"]=snap()
    if mode=="silero":
        c=s.VadModelConfig()
        c.silero_vad.model=str(path)
        c.sample_rate=16000
        c.num_threads=1
        model=s.VoiceActivityDetector(c,buffer_size_in_seconds=3)
        def call(x):
            model.reset()
            model.accept_waveform(x)
            model.flush()
            return not model.empty()
    else:
        model=s.SpeakerEmbeddingExtractor(s.SpeakerEmbeddingExtractorConfig(model=str(path),num_threads=1))
        db=s.SpeakerEmbeddingManager(model.dim)
        def embed(x):
            stream=model.create_stream()
            stream.accept_waveform(16000,x)
            stream.input_finished()
            return model.compute(stream)
        db.add("synthetic",embed(x))
        def call(x):
            return bool(db.search(embed(x),.5))
    for a in inputs:
        call(a)
    r["warm"]=snap()
    for name,a in zip(["synth","silence","noise"],inputs):
        times=[]
        for _ in range(50):
            start=time.monotonic()
            value=call(a)
            times.append((time.monotonic()-start)*1e3)
        r[name]=dict(median_ms=st.median(times),p95_ms=sorted(times)[47],detected=value)
    r["end"]=snap()
    print(mode,r["before"]["Rss"],r["warm"]["Rss"],r["end"]["Rss"],r["synth"])
    (out/f"{mode}.json").write_text(json.dumps(r))

if __name__=="__main__":
    if sys.argv[1]=="_":
        task=sys.argv[2]
        if task in ("silero","speaker"):
            features(task)
        else:
            {"prepare":prepare,"quality":quality,"imports":imports,"extras":extras,"sherpa":sherpa}[task]()
    else:
        for arg in sys.argv[1:]:
            subprocess.run([sys.executable,__file__,"_",arg],check=True,env=env)
