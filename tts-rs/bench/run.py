import json
import os
import statistics as st
import subprocess
import sys
import time
from pathlib import Path

script = Path(__file__).resolve()
out = Path(os.getenv("WORK", "work")).resolve()
base = Path(os.getenv("PIPER_SRC", "base/tts-piper")).resolve()
config = json.loads((base / "voice.example.json").read_text())
config["voice"] = "dmitri"
config["models"]["dmitri"]["path"] = "model.onnx"
texts = [
    "Готово.",
    "Свет в кухне выключен.",
    "Поставить таймер на 15 минут?",
    "Сегодня 29 декабря 2026 года.",
    "До отправления осталось 2 ч. 35 мин.",
    "Температура за окном минус 7 градусов.",
    "Сейчас 08:45, будильник сработает в 09:30.",
    "Установлена громкость 45%.",
    "До центра примерно 12 км.",
    "Включить Wi-Fi и Bluetooth?",
    "Заказ № 125 готов к выдаче.",
    "Курс изменился на 1,5 процента.",
    "Влажность: 54 процента; давление в норме.",
    "Осторожно! Дверь открыта.",
    "Прогноз на 01.02.2027: небольшой снег.",
    "Записать в список молоко, хлеб и яблоки?",
    "Встреча перенесена. Новое время: четверг, в половине третьего.",
    "Музей работает с десяти утра до семи вечера, кроме понедельника.",
    "С утра будет пасмурно, а к обеду выглянет солнце. Вечером возможен дождь. Возьми с собой зонт.",
    "Я проверил расписание на завтра. Сначала нужно забрать посылку и купить продукты. После обеда останется время на прогулку. Напомнить об этом утром?",
]
warm = "Проверка звука."
env = dict(os.environ, MALLOC_ARENA_MAX="2", MALLOC_TRIM_THRESHOLD_="262144",
           OPENBLAS_NUM_THREADS="1", OMP_NUM_THREADS="1", MKL_NUM_THREADS="1",
           NUMEXPR_NUM_THREADS="1", LC_ALL="C.UTF-8")
env.pop("MALLOC_MMAP_THRESHOLD_", None)

def proc(name, pid="self"):
    return {k: int(s.split()[0]) for line in Path(f"/proc/{pid}/{name}").read_text().splitlines()
            if line.endswith(" kB") for k, s in [line.split(":", 1)]}

def snap(pid="self"):
    return proc("smaps_rollup", pid) | {k: v for k, v in proc("status", pid).items() if k in ["VmRSS", "VmHWM"]}

def summarize(mode, after_warm, end, rows):
    ms = [r["ms"] for r in rows]
    result = dict(mode=mode, n=len(rows), warm_kib=after_warm, end_kib=end,
                  median_ms=st.median(ms), mean_ms=st.mean(ms),
                  p95_ms=sorted(ms)[(len(ms)*95-1)//100],
                  rtf=sum(ms)/sum(r["audio_ms"] for r in rows), rows=rows)
    (out / (mode + os.getenv("TRIAL","") + ".json")).write_text(json.dumps(result, ensure_ascii=False))
    print(mode, *[round(n, 3) for n in (after_warm["Rss"]/1024, end["Rss"]/1024,
          end["VmHWM"]/1024, end["Anonymous"]/1024, result["median_ms"], result["mean_ms"], result["rtf"])], flush=True)

def worker(mode, repeats):
    import ctypes
    if mode=="lean":
        sys.path.append(str(Path(sys.executable).parent.parent / "lib" / f"python{sys.version_info.major}.{sys.version_info.minor}" / "site-packages"))
    sys.path.insert(0, str(base))
    import worker as py
    py.BASE = out
    py.RUNTIME = out
    os.nice(5)
    if mode in ("t1", "t2"):
        config["threads"] = int(mode[1:])
    if mode in ("ort", "int8", "matmul"):
        spec = config["models"]["dmitri"]
        spec["path"] = "model.ort" if mode == "ort" else f"{mode}.onnx"
        spec["sha256"] = py.digest(out / spec["path"])
    if mode == "trim":
        trim = ctypes.CDLL(None).malloc_trim
    gen = py.load(config)
    gen(warm)
    after_warm = snap()
    rows = []
    for i, text in enumerate(texts * repeats):
        start = time.monotonic()
        m, wav = gen(text)
        if i < len(texts) and mode in ("py", "int8", "matmul") and not os.getenv("TRIAL"):
            (out / f"{mode}-{i}.wav").write_bytes(wav)
        del wav
        if mode == "trim":
            trim(0)
            m["gen_ms"] = round((time.monotonic()-start)*1000, 2)
        rows.append(dict(ms=m["gen_ms"], audio_ms=m["audio_ms"], trim_ms=m["trim_ms"], rss=proc("status")["VmRSS"]))
    summarize(mode, after_warm, snap(), rows)

def run(mode, repeats, trial=""):
    extra = {"jemalloc":"libjemalloc.so.2", "mimalloc":"libmimalloc.so.3"}
    e = env.copy()
    e["TRIAL"]=trial
    if mode in extra:
        e["LD_PRELOAD"] = extra[mode]
    opts=["-S"] if mode=="lean" else []
    subprocess.run([sys.executable, "-I", "-B", "-u", *opts, str(script), "_", mode, str(repeats)], check=True, env=e)

if __name__ == "__main__":
    if sys.argv[1] == "_":
        worker(sys.argv[2], int(sys.argv[3]))
    elif sys.argv[1] == "repeat":
        import random
        rng=random.Random(2357)
        order=[]
        for i in range(4):
            modes=["py","t2","ort","trim","int8"]
            rng.shuffle(modes)
            order.append(modes)
            for m in modes:
                run(m,1,f"-{i}")
        (out/"order.json").write_text(json.dumps(order))
    else:
        for m in sys.argv[1:]:
            run(m, int(os.getenv("REPEATS", "5" if m == "py" else "1")))
