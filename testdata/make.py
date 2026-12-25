"""python3 -B testdata/make.py [korean_judge.py 경로]"""

import json
from pathlib import Path
import runpy
import subprocess
import sys
import tempfile

HERE = Path(__file__).resolve().parent
ROOT = HERE.parent
JUDGE = Path(sys.argv[1]).resolve() if len(sys.argv) > 1 else (
    ROOT.parent / 'make-interfaces-feel-better/hooks/korean_judge.py'
)
SOURCES = {'emdash': ROOT / 'hooks/block_emdash.py', 'report': ROOT / 'hooks/report_guard.py', 'judge': JUDGE}
DASH = '\u2014'

# 임시 파일 이름과 작업 폴더만 고정한다.
STUB = '''import json, os, sys, time
from pathlib import Path
path = Path(sys.argv[-1])
assert path.parent == Path.cwd() == Path(os.environ['TMPDIR'])
assert path.match('korean-judge-*.txt')
call = dict(args=sys.argv[1:-1]+['$RULES'], system=path.read_text(), stdin=sys.stdin.read(),
            env={k:os.environ[k] for k in ('KOREAN_JUDGE_ACTIVE','MARK')}, cwd='$TMPDIR')
Path('call').write_text(json.dumps(call))
reply = json.loads(Path('stub').read_text())
if reply.get('timeout'): time.sleep(5)
sys.stdout.write(reply.get('stdout',''))
sys.stderr.write(reply.get('stderr',''))
sys.exit(reply.get('code',0))
'''


def dump(obj):
    return json.dumps(obj, ensure_ascii=False).replace(DASH, r'\u2014')


def save(name, cases):
    with (HERE / (name + '.jsonl')).open('w', encoding='utf-8') as out:
        for n, case in enumerate(cases, 1):
            print(dump(case), file=out)
    print(name, n)


def run(name, data, files=None, args=(), env=None, stub=None, missing=False):
    raw = dump(data)
    case = dict(input=raw, files=files or {}, args=args, env=env or {})
    with tempfile.TemporaryDirectory() as d:
        root = Path(d)
        for path, text in case['files'].items():
            (root / path).parent.mkdir(parents=True, exist_ok=True)
            (root / path).write_text(text, encoding='utf-8')
        child = dict(HOME=d, TMPDIR=d, PATH=d, CLAUDE_PLUGIN_DATA=d, MARK='keep', **case['env'])
        cmd = [sys.executable, '-I', '-B', str(SOURCES[name]), *args]
        if name == 'judge':
            case.update(stub=stub, missing=missing)
            (root / 'stub').write_text(dump(stub))
            if not missing:
                (root / 'claude').write_text('#!' + sys.executable + ' -I\n' + STUB)
                (root / 'claude').chmod(0o755)
            if stub.get('timeout'):
                # 원본 파일을 바꾸지 않고 이번 호출의 제한 시간만 줄인다.
                script = ('import runpy,sys; m=runpy.run_path(sys.argv[1]); '
                          'm["judge"].__globals__["JUDGE_TIMEOUT"]=0.5; sys.exit(m["main"](sys.argv[2:]))')
                cmd[3:3] = ['-c', script]
        proc = subprocess.run(cmd, input=raw.encode(), cwd=d, env=child, capture_output=True, check=True)
        case['answer'] = json.loads(proc.stdout) if proc.stdout else None
        if (root / 'call').exists():
            case['call'] = json.loads((root / 'call').read_text())
        if name == 'report':
            case['counts'] = {p.name: p.read_text() for p in sorted(root.glob('report-guard/*.count'))}
        assert not list(root.glob('korean-judge-*.txt'))
        return case


def edit(path='x.md', text='한글', tool='Write', **extra):
    return dict(tool_name=tool, tool_input=dict(file_path=path, content=text, **extra))


def emdash():
    for path in ('x.md', 'X.MD', 'd/a.MARKDOWN', 'a.MdX', 'x.md.txt', 'a', '<&>.md', '', None, 4):
        yield run('emdash', edit(path, '한' + DASH))
    for text in ('한', '한―', '한–', 'latin', 'A' + DASH, 'ㄱ' + DASH, '힣' + DASH, 'ᄀ' + DASH,
                 'ㆎ' + DASH, ['한', DASH], {'한': DASH}, 42, None, False):
        yield run('emdash', edit(text=text))
    for old in ('한', 'abc', ''):
        for tool in ('Edit', 'Write', 'MultiEdit'):
            yield run('emdash', edit('x.md', DASH, tool, new_string=DASH, old_string='한'), {'x.md': old})
    for data in ([], None, {}, {'tool_name': 'Edit', 'tool_input': []}):
        yield run('emdash', data)


def report():
    for text in ('', None, 0, True, 123, ['one', 'two'], {'abc': '한'}, 'one two', '글', 'a한 b c d e',
                 'a b c 한', 'a ' * 33 + '한 ' * 7, 'a ' * 7 + '한', 'ᄀ', 'ㄱ', '–', '―', DASH * 2,
                 '> ' + DASH, '   > a', '    > a', '\u3000> a', '```\na\n```', '~~~~\na\n~~~\nb',
                 '```js\ra\r```\rb', '``x`y``', '`a`', '![a](b)', '[x](y)', '<b>a</b>', '<https:x>',
                 '한https://a' + DASH, 'éwww.x' + DASH, '1www.x', 'www.a', 'HTTPſ://x', 'FİLE://a',
                 'ftp://a', 'computer://a', 'x@y.com', '(/a/b)', './a/b', 'a/b c/d', r'C:\dir\x',
                 r'(.\a\b)', r'한C:\a\b', r'~\a\b', 'x:/a/b', '한/foo', 'a/b(/c/d', '한\r\n> a'):
        yield run('report', dict(last_assistant_message=text))
    for sep in '\t\v\f\r\n\x1c\x1d\x1e\x1f\x85\xa0\u2003\u2028\u2029\u3000':
        yield run('report', dict(last_assistant_message=sep.join(['a', 'b', 'c', 'd', '한', 'a/b', r'c\d'])))
    for n in ('2', '3', 'bad'):
        yield run('report', dict(session_id='a/한', stop_hook_active=True, last_assistant_message='a'),
                  {'report-guard/a__.count': n})
    for q in ([], [1, {'question': 'a'}], [{'header': 'A', 'options': [{'preview': DASH}]}],
              [{'question': '한', 'options': [{'label': DASH, 'description': 'two'}]}, {'header': 4, 'question': 'a'}],
              [{'header': '<&>', 'question': DASH}], [{'question': '한'}]):
        for n in ('1', '3'):
            yield run('report', dict(hook_event_name='PreToolUse', tool_name='AskUserQuestion',
                                    tool_input=dict(questions=q)), {'report-guard/-ask.count': n})
    for q in (1, [{'question': 'a', 'options': True}]):
        yield run('report', dict(hook_event_name='PreToolUse', tool_name='AskUserQuestion',
                                 tool_input=dict(questions=q)), {'report-guard/-ask.count': '2'})
    row = dict(type='assistant', message=dict(content=[dict(type='text', text='a'), dict(type='text', text='b')]))
    for last in ('bad', dump(dict(type='assistant', message=dict(content=42))),
                 dump(dict(type='assistant', message=dict(content=[dict(type='text', text=True)]))), dump(dict(type='user', message=dict(content='x'))),
                 dump(dict(type='user', isMeta=True, message=dict(content='x'))),
                 dump(dict(type='user', message=dict(content=[dict(type='tool_result')])))):
        yield run('report', dict(transcript_path='log'), {'log': dump(row) + '\n' + last})


def patterns():
    module = runpy.run_path(str(JUDGE))
    rules = ['*', '**', '?', '??', '[]a]', '[!a]', '[^a]', '[a-z]', '[가-힣]', '[z-a]', '[a-c-e]',
             '[', '[[:bad:]]', '[a\\]]', '[\\-]', '[!/]', 'a/', '/a', '/a/', 'a/**/b', 'a/**',
             '**/b', 'a**/b', 'a/*/b', 'a/***/b', 'a/?/b', '!a', '*\n!a', 'a/\n!a/b', 'a/*\n!a/b',
             '\\#x', '\\!a', 'a   ', 'a\\  ', 'a\\', 'a\\*', '#x', '\ufeffa\r\n', '']
    rules += ['[[:' + key + ':]]' for key in module['POSIX_CLASSES']]
    with tempfile.TemporaryDirectory() as d:
        root = Path(d)
        (root / '.git').touch()
        for rule in rules:
            for i, path in enumerate(('a', 'x/a', 'a/b', 'ab', 'a/x/y/b', '한', '5', '!', 'a ', '#x', '!a', 'a*')):
                name = '.hookgame' if i % 2 else '.hookignore'
                (root / name).write_text(rule, encoding='utf-8')
                answer = module['listed'](path, d, name, name == '.hookgame')
                yield dict(name=name, rule=rule, path=path, answer=answer)


def judge():
    def verdict(*quotes):
        findings = [dict(quote=q, rule=' 규칙 ', fix=' 고친 말 ') for q in quotes]
        return dict(stdout=dump(dict(structured_output=dict(verdict='deny' if quotes else 'allow', findings=findings))))

    def case(data=None, files=None, flags=(), scope='korean', stub=None, **kw):
        base = {'.git': '', 'rules': '# 원문\r\n## 절\r\n본문\n### 하위\n글\n##\u3000뒤\n끝'}
        return run('judge', edit() if data is None else data, base | (files or {}),
                   ['--rules', 'rules', '--scope=' + scope, *flags], stub=stub or verdict('한글'), **kw)

    for stub in (verdict(), verdict('한글'), verdict('없는 말'), verdict(' 한글 ', '글', '없는 말', ''),
                 dict(stdout='broken', stderr='오류' * 180, code=7), dict(stdout='null'), dict(stdout='[]'),
                 dict(stdout='{}'), dict(stdout='{"subtype":"error"}'), dict(stdout='{"is_error":true,"result":"실패"}'),
                 dict(stdout=dump({'result': '가' * 320})), dict(timeout=True)):
        yield case(stub=stub)
    yield case(missing=True)
    yield case(env={'KOREAN_JUDGE_ACTIVE': '1'})
    yield case(flags=['--model=m', '--effort', 'high', '--label=검사', '--section', '## 절'])
    yield case(flags=['--rules=~/rules'])
    yield case(flags=['--section', '# 없음'])
    yield case(flags=['--rules', 'missing'])
    yield case(files={'x.md': '한글'})
    yield case(files={'x.md': '영어'}, data=edit(text='영어\r\n한글\n뒤'))
    for path in ('tests/a', 'test_a.py', 'x_test.go', 'a.spec.ts', 'test.rs', 'AGENTS.md', 'skills/a.md',
                 '.git/x', '.github/x', 'Cargo.lock', 'README.md', 'a.html', 'ui/a.ts', '한글.md'):
        yield case(edit(path), scope='copy')
    for text in (None, 33, [], 'english', 'ᄀ', '한글\v1\f2\x1c3\x1d4\x1e한\x85a\u2028b\u2029c',
                 ['한글', None, 1], {'z': '한글', 'a': True}, '한' * 20001):
        yield case(edit(text=text))
    for data in ([], edit(tool='Read'), edit(tool='Edit', old_string='한글', new_string='한글\na'),
                 edit(tool='Edit', new_string='0\n1\n2\n3\n한글\n4\n5\n6\n7'),
                 edit(tool='MultiEdit', edits=[None, {'new_string': '한글'}, {'new_string': '둘'}])):
        yield case(data)
    for rule in ('', '#주석', '*.md', 'a/**', '*.md\n!x.md'):
        yield case(files={'.hookgame': rule, 'game': '대사'}, flags=['--game-rules=game', '--game-label', '게임'])
    yield case(files={'.hookgame': ''}, flags=['--game-rules=missing'])
    yield case(files={'.hookignore': '*.md'})
    yield case(files={'.hookignore': '*.md\n!x.md'})


if __name__ == '__main__':
    for generate in (emdash, report, patterns, judge):
        save(generate.__name__, generate())
