from run import out, script, texts, st, json
from importlib.metadata import version
import platform
import hashlib

def read(name):
    return json.loads((out/f"{name}.json").read_bytes())

def spread(xs):
    return [min(xs),st.median(xs),max(xs)]

results={"machine":platform.machine(),"python":platform.python_version(),"phrases":texts}
results["packages"]={x:version(x) for x in ["numpy","piper-tts","onnxruntime","onnx","sherpa-onnx","scipy"]}
results["models"]={}
for name in ["model.onnx","model.onnx.json","model.ort","int8.onnx","silero_vad.onnx","wespeaker_en_voxceleb_resnet34.onnx"]:
    f=out/name
    results["models"][name]={"size":f.stat().st_size,"sha256":hashlib.sha256(f.read_bytes()).hexdigest()}
for name in ["py","t1","t2","trim","jemalloc","mimalloc","lean","imports","ort","int8","rust","mapped","rust8","sherpa","silero","speaker","phones","http","quality","qemu","qemu-ort","pressure","order"]:
    results[name]=read(name)
results["runs"]={}
for mode in results["order"][0]:
    ds=[read(f"{mode}-{i}") for i in range(len(results["order"]))]
    results["runs"][mode]=dict(end_kib=spread([d["end_kib"]["Rss"] for d in ds]),
        peak_kib=spread([d["end_kib"]["VmHWM"] for d in ds]),
        median_ms=spread([d["median_ms"] for d in ds]),rtf=spread([d["rtf"] for d in ds]),series=ds)
results["required_ops"]=[s for s in (out/"operators.config").read_text().splitlines() if not s.startswith("#")]
(script.parent/"results.json").write_text(json.dumps(results,ensure_ascii=False,indent=1,allow_nan=False)+"\n")
