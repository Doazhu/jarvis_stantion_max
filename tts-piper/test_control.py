import importlib.util,json,sys,tempfile,types,unittest
from pathlib import Path
from unittest import mock
HERE=Path(__file__).resolve().parent
sys.path.insert(0,str(HERE))
import control as c
spec=importlib.util.spec_from_file_location('voice_watch',HERE/'voice-watch.py')
w=importlib.util.module_from_spec(spec);spec.loader.exec_module(w)

class Keep(unittest.TestCase):
    def setUp(self):
        self.t=tempfile.TemporaryDirectory();self.addCleanup(self.t.cleanup)
        self.run_dir=Path(self.t.name)
        self.live={};self.calls=[]
        def launch(name,argv):
            self.calls.append((name,argv));c.ensure(not c.idfile(name).exists(),'already_started')
            self.live[name]={'pid':900,'pg':900,'start':9};c.idfile(name).write_text(json.dumps(self.live[name]))
        self.table={}
        for k,v in dict(RUNTIME=self.run_dir,STATION='192.0.2.7',launch=launch,proc=lambda p:self.table.get(p),
                        groups=lambda pg:iter([d for d in self.table.values() if d['pg']==pg]),
                        check_ha=lambda:self.calls.append(('ha',None)),mem=lambda:2000,config=lambda:{'min_start_mib':950},
                        find=lambda a:[]).items():
            m=mock.patch.object(c,k,v);m.start();self.addCleanup(m.stop)
        m=mock.patch.object(c,'start_piper',lambda cfg:launch('piper',c.PROOT));m.start();self.addCleanup(m.stop)
        (self.run_dir/'auth').write_text('0'*64)
    def alive(self,name,pid):
        d={'pid':pid,'pg':pid,'start':5};self.table[pid]=d;c.idfile(name).write_text(json.dumps(d))
    def stale(self,name,pid):c.idfile(name).write_text(json.dumps({'pid':pid,'pg':pid,'start':1}))
    def test_dead_tunnel_is_restored_without_touching_piper(self):
        self.alive('piper',100);self.stale('tunnel',200)
        self.assertTrue(c.keep())
        self.assertEqual([x[0] for x in self.calls],['tunnel'])
        self.assertEqual(self.calls[0][1][-1],'root@192.0.2.7')
    def test_reused_pid_does_not_block(self):
        self.alive('piper',100);self.stale('tunnel',200);self.table[200]={'pid':200,'pg':200,'start':77}
        c.keep();self.assertEqual([x[0] for x in self.calls],['tunnel'])
    def test_orphan_group_is_refused(self):
        self.alive('piper',100);self.stale('tunnel',200);self.table[201]={'pid':201,'pg':200,'start':78}
        with self.assertRaisesRegex(ValueError,'unconfirmed_group'):c.keep()
    def test_healthy_is_left_alone(self):
        self.alive('piper',100);self.alive('tunnel',200);c.keep();self.assertEqual(self.calls,[])
    def test_stop_disables_watch(self):
        (self.run_dir/'auth').unlink();self.assertFalse(c.keep());self.assertEqual(self.calls,[])
    def test_no_address_is_refused(self):
        with mock.patch.object(c,'STATION',''),self.assertRaisesRegex(ValueError,'station_ip'):c.ssh()
    def test_backoff(self):
        x=w.Watch();n=[]
        with mock.patch.object(w,'LOG',self.run_dir/'watch.log'),mock.patch.object(c,'healthy',lambda:False),\
             mock.patch.object(c,'keep',lambda:n.append(1) or c.ensure(False,'ssh_refused')):
            for t in range(100,300):x.tick(t)
        self.assertEqual((len(n),x.delay),(7,60))
        self.assertEqual((self.run_dir/'watch.log').read_text().count('ssh_refused'),1)
class Reload(unittest.TestCase):
    def test_only_own_group_memory_is_credited(self):
        spec=importlib.util.spec_from_file_location('piper_reload',HERE/'piper-reload.py')
        r=importlib.util.module_from_spec(spec);spec.loader.exec_module(r)
        with tempfile.TemporaryDirectory() as t:
            for pid,kb in ((10,1024),(11,2048),(12,9999)):
                (Path(t)/str(pid)).mkdir();(Path(t)/str(pid)/'status').write_text('VmRSS:\t 5 kB\nRssAnon:\t %d kB\n'%kb)
            fake=types.SimpleNamespace(groups=lambda pg:iter([{'pid':10,'pg':pg},{'pid':11,'pg':pg}]))
            self.assertEqual(r.held_mib(fake,10,Path(t)),3)

if __name__=='__main__':unittest.main()
