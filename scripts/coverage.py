"""Check statement counts per production package and each critical scope."""
from pathlib import Path
from collections import defaultdict
import re
import sys

ROOT = 'github.com/Zubrium/crico/'
EXAMPLES = {'sdk/presentation/demo-service','cli/infrastructure/testservice','cli/presentation/crico'}
CRITICAL = {'sdk/application/access.go'}
# Check execution admission, completion, idempotency and lease fencing
# independently so a high package average cannot hide a critical regression.
CRITICAL_FUNCTIONS = {
    'sdk/application/execution.go': {'apply', 'finish', 'intentHash', 'hashIntent', 'cancel'},
    'sdk/application/leases.go': {'acquire', 'validLease'},
}

def function_ranges(path):
    starts = []
    for line, source in enumerate(Path(path).read_text().splitlines(), 1):
        match = re.match(r'^func (?:\([^)]*\) )?(\w+)\(', source)
        if match:
            starts.append((line, match.group(1)))
    return starts

def check(paths):
    blocks = {}
    for path in paths:
        for line in path.read_text().splitlines()[1:]:
            location, size, hits = line.split()
            file = location.split(':')[0].removeprefix(ROOT)
            key = (file, location, int(size))
            blocks[key] = blocks.get(key, False) or int(hits) > 0
    groups = defaultdict(lambda: [0,0])
    ranges = {file: function_ranges(file) for file in CRITICAL_FUNCTIONS if Path(file).exists()}
    for (file, _, size), covered in blocks.items():
        package = str(Path(file).parent)
        if package in EXAMPLES:
            continue
        for group in [package] + ([file] if file in CRITICAL else []):
            groups[group][0] += size * covered
            groups[group][1] += size
    for (file, location, size), covered in blocks.items():
        if file not in ranges:
            continue
        line = int(location.split(':')[1].split('.')[0])
        name = next((name for start, name in reversed(ranges[file]) if start <= line), None)
        if name in CRITICAL_FUNCTIONS[file]:
            group = file + ':' + name
            groups[group][0] += size * covered
            groups[group][1] += size
    expected = {str(f.parent) for root in ('cli','sdk') for f in Path(root).rglob('*.go')
                if not f.name.endswith('_test.go') and re.search(r'^func ', f.read_text(), re.M)} - EXAMPLES
    expected.update(p for p in CRITICAL if Path(p).exists())
    functions = {file + ':' + name for file in ranges for name in CRITICAL_FUNCTIONS[file]}
    expected.update(functions)
    failed = not expected
    for group in sorted(expected):
        hits,total = groups[group]
        threshold = 90 if group in CRITICAL or group in functions else 80
        ok = total > 0 and hits*100 >= threshold*total
        print('OK' if ok else 'FAIL', group, f'{hits}/{total}', f'min {threshold}%')
        failed |= not ok
    return failed

if __name__ == '__main__':
    sys.exit(check([Path('cli/coverage.out'),Path('sdk/coverage.out'),Path('tests/e2e/coverage.out'),
                    Path('tests/integration/coverage.out')]))
