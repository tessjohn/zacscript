"""Collect independent resource samples or rebuild the offline history page."""

import datetime
from html import escape
import json
import math
from pathlib import Path
import platform
import re
import statistics
import subprocess
import sys
import tempfile
import time

ROOT = Path('benchmarks')
RESULTS = ROOT / 'results'


def output(*args):
    return subprocess.check_output(args, text=True).strip()


def measure(mode, tmp):
    samples = {}
    zac = tmp / 'zac'
    if mode != 'gc':
        subprocess.run(['go', 'build', '-o', zac, '.'], check=True)
    if mode in ('resources', 'startup'):
        script = tmp / 'empty.zac'
        script.touch()
        subprocess.run([zac, script], check=True)
        times = samples['startup_ns'] = []
        for _ in range(30):
            start = time.perf_counter_ns()
            subprocess.run([zac, script], check=True)
            times.append(time.perf_counter_ns() - start)
    if mode in ('resources', 'memory'):
        if sys.platform != 'linux' or not Path('/usr/bin/time').exists():
            sys.exit('Peak RSS requires Linux and GNU time at /usr/bin/time')
        rss = tmp / 'rss'
        for app in sorted((ROOT / 'apps').glob('*.zac')):
            peaks = samples['rss_kib/' + app.stem] = []
            for _ in range(10):
                subprocess.run(['/usr/bin/time', '-f', '%M', '-o', rss, zac, app], check=True)
                peaks.append(int(rss.read_text()))
    if mode in ('resources', 'gc'):
        raw = output('go', 'test', '-run=^$', '-bench=^BenchmarkStringGC$',
                     '-benchtime=1x', '-count=100', '.')
        pauses = re.findall(r'^BenchmarkStringGC(?:-\d+)?\s+1\s+([\d.]+) ns/op', raw, re.M)
        if len(pauses) != 100:
            sys.exit(raw)
        samples['gc_ns'] = list(map(float, pauses))
    return samples


def collect(mode):
    stamp = datetime.datetime.now(datetime.timezone.utc).strftime('%Y%m%dT%H%M%SZ')
    record = dict(revision=output('git', 'rev-parse', 'HEAD'),
                  dirty=bool(output('git', 'status', '--porcelain')),
                  platform=platform.platform(), go=output('go', 'version'))
    with tempfile.TemporaryDirectory() as tmp:
        record['samples'] = measure(mode, Path(tmp))
    folder = Path(tempfile.mkdtemp(prefix=f'{stamp}-{mode}-', dir=RESULTS))
    (folder / 'resources.json').write_text(json.dumps(record, indent=2) + '\n')
    print(folder)
    for name, values in record['samples'].items():
        print(name, 'median:', statistics.median(values), 'p95:', p95(values), 'max:', max(values))


def p95(values):
    return sorted(values)[math.ceil(.95 * len(values)) - 1]


def programs(path, expected):
    samples = {}
    for name, ns in re.findall(r'^BenchmarkPrograms/(\S+)\s+\d+\s+([\d.]+) ns/op',
                               path.read_text(), re.M):
        samples.setdefault(name, []).append(float(ns))
    if not samples or any(len(series) != 10 for series in samples.values()):
        raise ValueError(f'Expected ten samples per program in {path}')
    # Go omits the CPU suffix at GOMAXPROCS=1. Match the entire recorded
    # suite before stripping anything: invoices and invoices-2 can coexist.
    if samples.keys() == expected:
        return samples
    suffix = re.search(r'-\d+$', next(iter(samples)))
    if suffix and {name + suffix[0] for name in expected} == samples.keys():
        return {name.removesuffix(suffix[0]): values for name, values in samples.items()}
    raise ValueError(f'Benchmark names do not match recorded workloads in {path}')


def history():
    archive = ROOT / 'history'
    legacy = {'calls', 'lists', 'loop', 'maps', 'objects', 'strings',
              'awfy/list', 'awfy/sieve', 'awfy/towers'}
    yield 'Legacy · no warm-up', '5d2a22a', programs(archive / '5d2a22a.txt', legacy)
    folders = {p.name: p for root in (RESULTS, archive) for p in root.glob('????????T??????Z-*')}
    for name, folder in sorted(folders.items()):
        date = datetime.datetime.strptime(name[:16], '%Y%m%dT%H%M%SZ').strftime('%Y-%m-%d %H:%M:%S UTC')
        resource = folder / 'resources.json'
        if resource.exists():
            run = json.loads(resource.read_text())
            rev = run['revision'][:7] + (' + edits' if run['dirty'] else '')
            yield date, rev, run['samples']
        elif (folder / 'summary.txt').is_file() and (folder / 'summary.txt').stat().st_size:
            meta = (folder / 'metadata.txt').read_text().splitlines()
            duration = meta[2].split(', ')[2].split()[0]
            if duration == '1x':
                continue
            suite = meta[2].split(',')[0].split()[-1]
            inputs = re.findall(r'^[0-9a-f]+ benchmarks/(micro|awfy|apps)/([^/\n]+)\.zac$',
                                '\n'.join(meta), re.M)
            expected = {name if group == 'micro' else f'{group}/{name}'
                        for group, name in inputs if suite in ('all', group)}
            label = f'{date} · {duration}'
            if meta[1] != 'base: none':
                yield label, meta[1].split()[-1][:7] + ' base', programs(folder / 'base.txt', expected)
            rev = meta[0].split()[-1][:7]
            dirty = not meta[5].startswith('Current source')
            yield label, rev + (' + edits' if dirty else ''), programs(folder / 'current.txt', expected)


def dashboard():
    groups = {'Applications': {}, 'Startup': {}, 'Peak RSS': {}, 'GC latency': {},
              'Algorithms': {}, 'Micro': {}}
    for date, rev, samples in history():
        for key, values in samples.items():
            prefix, _, name = key.partition('/')
            group = {'apps': 'Applications', 'awfy': 'Algorithms', 'startup_ns': 'Startup',
                     'gc_ns': 'GC latency', 'rss_kib': 'Peak RSS'}.get(prefix, 'Micro')
            title = {'startup_ns': 'Empty script', 'gc_ns': 'String collection'}.get(prefix, name or key)
            groups[group].setdefault(title, []).append((date, rev, values))

    sections = []
    for group, series in groups.items():
        scale, unit = {'Peak RSS': (1024, 'MiB'), 'GC latency': (1000, 'µs')}.get(group, (1e6, 'ms'))
        rows = []
        for name, runs in sorted(series.items()):
            largest = max(statistics.median(values) for _, _, values in runs)
            rows.append(f'<h3>{escape(name)}</h3>')
            for date, rev, values in reversed(runs):
                median = statistics.median(values)
                tail = f'p95 {p95(values)/scale:.2f}' if len(values) >= 20 else f'max {max(values)/scale:.2f}'
                rows.append(f'''<div class="run"><div><strong>{escape(rev)}</strong>
                    <small>{escape(date)}</small></div>
                    <div class="track"><div style="width:{100*median/largest:.2f}%"></div></div>
                    <div class="result">{median/scale:.2f} {unit}<small>{tail} {unit} · n={len(values)}</small></div></div>''')
        sections.append(f'<section><h2>{group}</h2>{"".join(rows) or "No measurements yet."}</section>')
    page = (ROOT / 'dashboard.html').read_text().replace('<!-- results -->', '\n'.join(sections))
    target = RESULTS / 'dashboard.html'
    target.write_text(page)
    print(target)


if __name__ == '__main__':
    RESULTS.mkdir(exist_ok=True)
    if sys.argv[1] == 'dashboard':
        dashboard()
    else:
        collect(sys.argv[1])
