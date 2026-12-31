"""Run the real boot hook against fake processes and a private boot marker."""
from pathlib import Path
import hashlib
import os
import subprocess
import tempfile
import unittest


SCRIPT = Path(__file__).resolve().parents[2] / 'scripts/studio-boot.sh'
CURRENT = '00000000-0000-0000-0000-000000000000'


class StudioBoot(unittest.TestCase):
    def setUp(self):
        root = tempfile.TemporaryDirectory()
        self.addCleanup(root.cleanup)
        self.root = Path(root.name)
        self.boot = self.root / SCRIPT.name
        self.boot.write_bytes(SCRIPT.read_bytes())
        self.launcher = self.root / 'start-bridge.sh'
        self.bridge = self.root / 'quasar-bridge'
        self.marker = self.root / 'studio-boot.id'
        self.marker.write_text('previous-boot\n')
        self.marker.chmod(0o600)
        self.events = self.root / 'events'
        self.events.touch()

        def stub(name, body):
            f = self.root / name
            f.write_text('#!/bin/sh\nset -eu\n' + body + '\n')
            f.chmod(0o700)

        stub('id', 'echo 0')
        stub('stat', """case "$3" in studio-boot.id) echo 0:600;; *) echo 0:700;; esac""")
        stub('cat', f"""case "$1" in /proc/*) echo {CURRENT};; *) exec /bin/cat "$@";; esac""")
        stub('pgrep', """case "$2" in
            jarvis-control) if [ -f started ]; then echo 101; fi;;
            quasar-bridge) if [ -f active ]; then echo 102; fi;;
            esac""")
        stub('readlink', """case "$1" in
            /proc/101/exe) echo "$PWD/jarvis-control";;
            /proc/102/exe) echo "$PWD/quasar-bridge";;
            esac""")
        stub('setsid', 'exec "$@"')
        stub('jarvis-control', 'echo "agent $1" >>events; : >started')
        stub('quasar-bridge', 'exit 22')
        stub('start-bridge.sh', 'test "$2" = "$PWD"; echo "bridge $1" >>events')
        stub('timeout', """case "$*" in
            *18095) if [ ! -f phone ]; then touch phone; exit 1; fi;;
            *8090) :;;
            *) exit 1;;
            esac
            echo "HTTP/1.0 200 OK" """)
        # The fake wait ends once the fake agent has completed its exec.
        stub('sleep', 'while [ ! -f started ]; do /bin/sleep 0.02; done')
        if not any((Path(p) / 'sha256sum').exists() for p in os.get_exec_path()):
            stub('sha256sum', 'exec shasum -a 256 "$@"')
        (self.root / 'studio-boot.sha256').write_text(''.join(
            hashlib.sha256(f.read_bytes()).hexdigest() + '  ' + str(f) + '\n'
            for f in (self.launcher, self.bridge)))

    def launch(self, expect=0):
        job = subprocess.run(['/bin/sh', self.boot, self.launcher, self.root],
                             env={**os.environ, 'PATH': str(self.root) + ':' + os.environ['PATH']},
                             timeout=12, cwd=self.root)
        self.assertEqual(job.returncode, expect)
        return self.events.read_text().splitlines()

    def test_install_boot_is_inert(self):
        self.marker.write_text(CURRENT + '\n')
        self.assertEqual(self.launch(), [])

    def test_cold_boot_delayed_phone_and_duplicate(self):
        result = ['agent serve', 'bridge --take-over']
        self.assertEqual(self.launch(), result)
        self.assertTrue((self.root / 'phone').exists())
        self.assertEqual(self.launch(), result)

    def test_existing_bridge(self):
        (self.root / 'active').touch()
        self.assertEqual(self.launch(), ['agent serve'])

    def test_changed_launcher(self):
        self.launcher.write_text('exit 23\n')
        self.assertEqual(self.launch(1), ['agent serve'])

    def test_missing_marker(self):
        self.marker.unlink()
        self.assertEqual(self.launch(1), [])


if __name__ == '__main__':
    unittest.main()
