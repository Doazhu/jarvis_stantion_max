package main

import (
	"encoding/json"
	"time"
)

var speakerKeys = []string{"bridge", "mic", "takes", "audio", "meta", "ca", "piperHTTP", "testProfile", "model", "weather", "last_voice", "hardware"}

func compose(cfg nodeConfig, local object, station Reply, ms int, probes map[string]nodeView) (object, stationState) {
	var state stationState
	var detail object
	if station.OK {
		var raw rawMap
		if json.Unmarshal(station.Data, &raw) == nil && json.Unmarshal(station.Data, &state) == nil {
			detail = object{}
			for _, k := range speakerKeys {
				if v, ok := raw[k]; ok {
					detail[k] = v
				}
			}
		}
	}
	online := detail != nil
	return object{"nodes": boardNodes(cfg, station.Data, online, ms, local, probes), "station": detail,
		"tts": object{"voice": local["voice"], "rtf": local["rtf"], "vosk_pid": local["vosk"]}, "online": online, "ts": time.Now().Unix()}, state
}
func (n *Node) board() Reply {
	return n.cached("board", 3000*time.Millisecond, func() Reply {
		cfg, notice := defaultNodes(), ""
		if d, e := n.store.read("nodes"); e != nil {
			notice = outcome(e).Error
		} else if v, e := parseNodes(d.Full); e != nil {
			notice = d.Notice
		} else {
			cfg = v
		}
		found := n.probes.latest(cfg, 300*time.Millisecond)
		local := n.edge()
		t := time.Now()
		other := n.call(Request{Op: "board"})
		v, state := compose(cfg, local, other, int(time.Since(t).Milliseconds()), found)
		if notice != "" {
			v["nodes_error"] = notice
		}
		n.seen = stationView{time.Now(), v["online"] == true, state}
		return done(v)
	})
}
func (n *Node) nodeList() Reply {
	r := n.board()
	if !r.OK {
		return r
	}
	var m rawMap
	if json.Unmarshal(r.Data, &m) != nil {
		return outcome(errInvalid)
	}
	v := object{"nodes": m["nodes"], "ts": m["ts"]}
	if e := m["nodes_error"]; e != nil {
		v["nodes_error"] = e
	}
	return done(v)
}
