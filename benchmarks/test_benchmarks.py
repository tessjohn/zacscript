"""Exercise the real CLI and dashboard, without timing thresholds."""

import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest


class BenchmarkChecks(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name).resolve()

    def test_strings(self):
        zac = self.root / 'zac'
        subprocess.run(['go', 'build', '-o', zac, '.'], check=True)
        for suite in ('micro', 'compare'):
            source = Path(f'benchmarks/{suite}/strings.zac').read_text()
            self.assertIn('s = s + "x"', source)
            for expression in ('s + "x"', 's', 's + "y"'):
                with self.subTest(suite=suite, expression=expression):
                    script = self.root / 'strings.zac'
                    script.write_text(source.replace('s = s + "x"', 's = ' + expression))
                    run = subprocess.run([zac, script], capture_output=True, text=True)
                    if expression == 's + "x"':
                        self.assertEqual(run.returncode, 0, run.stderr)
                        self.assertEqual(run.stdout, '20000\n' if suite == 'compare' else '')
                    else:
                        self.assertEqual(run.returncode, 70, run.stderr)
                        self.assertIn('Assertion failed', run.stderr)

    def test_numeric_names(self):
        binary = self.root / 'bench'
        subprocess.run(['go', 'test', '-c', '-o', binary, '.'], check=True)
        bench = self.root / 'benchmarks'
        for name in ('history', 'micro', 'awfy'):
            shutil.copytree(Path('benchmarks') / name, bench / name)
        for name in ('measure.py', 'dashboard.html', 'run.sh'):
            shutil.copy(Path('benchmarks') / name, bench)
        (bench / 'apps').mkdir()
        for cpus in (1, 2):
            for names in (['invoices-2'], ['invoices-2', 'invoices']):
                with self.subTest(cpus=cpus, names=names):
                    for path in (bench / 'apps').glob('*.zac'):
                        path.unlink()
                    folder = bench / 'results' / '20260101T000000Z-apps-test'
                    folder.mkdir(parents=True, exist_ok=True)
                    meta = 'current: 1234567\nbase: none\nsuite: apps, 10 samples, 1ms per benchmark\ngo version\nLinux\nCurrent source, harness and input blob IDs:\n'
                    for name in names:
                        path = bench / 'apps' / (name + '.zac')
                        path.write_text('assert 1 == 1;')
                        blob = subprocess.check_output(['git', 'hash-object', path], text=True).strip()
                        meta += f'{blob} {path.relative_to(self.root)}\n'
                    (folder / 'metadata.txt').write_text(meta)
                    (folder / 'summary.txt').write_text('complete\n')
                    with (folder / 'current.txt').open('w') as out:
                        subprocess.run([binary, '-test.run=^$', '-test.bench=^BenchmarkPrograms$/^apps$',
                                        '-test.benchtime=1ms', '-test.count=10'], cwd=self.root,
                                       env=dict(os.environ, GOMAXPROCS=str(cpus)), stdout=out, check=True)
                    subprocess.run([bench / 'run.sh', 'dashboard'], cwd=self.root, check=True)
                    page = (bench / 'results/dashboard.html').read_text()
                    self.assertEqual(page.count('<h3>invoices-2</h3>'), 1)
                    self.assertEqual(page.count('<h3>invoices</h3>'), len(names) - 1)


if __name__ == '__main__':
    unittest.main()
