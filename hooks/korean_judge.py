"""PreToolUse 훅: 파일에 들어갈 한국어 문장을 별도 모델이 규칙과 대조해 판정한다.

Write/Edit/MultiEdit이 새로 들이는 줄 가운데 한글이 든 줄과 그 앞뒤 세 줄 안의 새 줄을
골라 판정 모델(기본 Claude Sonnet 5.6, effort medium)에게 보낸다. 앞뒤 줄을 함께 보내야
판정 모델이 한글 문구 옆의 코드까지 본다. 한국어 이름표 바로 아래 줄에서 예외 문자열을
그대로 띄우는 코드가 그런 예다. 한글이 든 새 줄이 없으면 모델을 부르지 않는다.
규칙에 분명히 걸리는 표현이 있으면 deny를 돌려주며, 걸린 표현을 각각 하나씩 어긴 규칙,
고칠 말과 함께 적는다. 같은 규칙을 여러 군데에서 어겼으면 그 수만큼 적는다. 그 밖에는
아무것도 출력하지 않아 도구 호출이 그대로 진행된다. 판정 모델 호출이 실패하면 막지 않고 통과시키되 그
사실을 systemMessage로 알린다.

편집 대상 파일이 든 git 저장소의 루트에 .hookignore가 있으면 .gitignore와 같은 문법으로 읽고,
대상 파일이 거기 걸리면 모델을 부르지 않고 통과시킨다. 하위 디렉터리의 .hookignore는 읽지 않는다.
?와 [...]는 git과 달리 UTF-8 바이트 하나가 아니라 글자 하나에 맞는다.

Claude Code 프로세스는 뜰 때 정한 플러그인 폴더의 훅을 끝날 때까지 쓴다. 그래서 플러그인을 올린 뒤에도
오래 떠 있는 세션은 옛 판의 이 스크립트를 부른다. 플러그인 캐시(plugins/cache/<마켓플레이스>/<플러그인>/<판>)에
있는 이 스크립트가 installed_plugins.json에 적힌 설치 판이 아니면, 설치 판의 같은 스크립트를 대신 실행하고
그 종료 코드를 그대로 돌려준다. 인자 가운데 이 판의 폴더 안을 가리키는 경로는 설치 판의 같은 경로로 바꾼다.

인자
  --rules PATH       규칙 원문 파일. ~ 는 홈 디렉터리로 바꾼다.
  --section HEADING  그 파일에서 이 제목으로 시작하는 절만 쓴다(같거나 높은 단계의
                     다음 제목 앞까지). 없으면 파일 전체를 쓴다.
  --scope copy|korean
                     copy: 화면에 보이는 문구, README, 사용자에게 공개하는 문서
                     페이지(처리방침, 약관, 도움말)를 판정한다(write.md 대상).
                     마크다운이 공개 페이지인지는 판정 모델이 가리고, 에이전트
                     지침 파일은 모델을 부르지 않고 통과시킨다.
                     korean: 파일 속 한국어 문장 전부를 판정한다.
  --label TEXT       거부 사유 첫 줄에 붙일 이름.
  --model ID, --effort LEVEL
                     판정 모델과 effort. 기본값은 claude-sonnet-5-6, medium.

같은 스크립트를 로컬 훅과 플러그인 훅이 함께 쓴다. 판정 모델은 사용자의 claude CLI로
부르며, 그 호출은 설정 파일의 훅과 MCP 서버를 읽지 않고 도구도 쓰지 않는다.
"""

import argparse
import contextlib
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile

JUDGE_TIMEOUT = 150
MAX_CHARS = 20000
CONTEXT = 3
GUARD_ENV = "KOREAN_JUDGE_ACTIVE"
FORWARD_ENV = "KOREAN_JUDGE_FORWARDED"
HOOKIGNORE = ".hookignore"
# git도 Windows와 macOS에서는 기본으로 대소문자를 가리지 않는다.
IGNORECASE = sys.platform in ("win32", "darwin")
NOTHING = r"(?!)"

HANGUL = re.compile(r"[가-힣ㄱ-ㆎ]")
HOME = os.path.expanduser("~")
MD_SUFFIXES = (".md", ".markdown", ".mdx")
TEST_DIRS = {"test", "tests", "__tests__", "__snapshots__", "testdata", "fixtures"}
TEST_NAME = re.compile(r"(^tests?\.rs$|_tests?\.[a-z]+$|\.(test|spec)\.[a-z]+$|^test_.*\.py$)", re.I)
LOCKFILES = {"package-lock.json", "cargo.lock", "yarn.lock", "pnpm-lock.yaml", "poetry.lock"}
AGENT_FILES = {"claude.md", "agents.md", "gemini.md", "skill.md"}

POSIX_CLASSES = {
    "alnum": "A-Za-z0-9",
    "alpha": "A-Za-z",
    "blank": "\\t ",
    "cntrl": "\\x00-\\x1f\\x7f",
    "digit": "0-9",
    "graph": "\\x21-\\x7e",
    "lower": "a-z",
    "print": "\\x20-\\x7e",
    "punct": "!-/:-@\\[-`{-~",
    "space": "\\t-\\r ",
    "upper": "A-Z",
    "xdigit": "0-9A-Fa-f",
}

SCHEMA = {
    "type": "object",
    "properties": {
        "verdict": {"type": "string", "enum": ["allow", "deny"]},
        "findings": {
            "type": "array",
            "items": {
                "type": "object",
                "properties": {
                    "quote": {"type": "string"},
                    "rule": {"type": "string"},
                    "fix": {"type": "string"},
                },
                "required": ["quote", "rule", "fix"],
            },
        },
    },
    "required": ["verdict", "findings"],
}

SCOPES = {
    "copy": (
        "In scope means text the rules below govern: words a user interface shows to its users "
        "(labels, buttons, descriptions, helper text, tooltips, empty states, dialogs, notifications, "
        "toasts, status lines, error messages, installer, landing and login pages, localization "
        "catalog entries), the prose of a README, and pages published for users from Markdown or "
        "HTML, such as a privacy policy, terms of use, or a help or documentation site. Out of "
        "scope: code comments, developer log lines, identifiers, test names and fixtures, commit "
        "messages, internal design documents and plans, and anything you cannot tell is shown to "
        "users."
    ),
    "korean": (
        "In scope means every Korean sentence or phrase written in the file: documents, READMEs, "
        "code comments, user-facing strings, messages and notes. Out of scope: identifiers and "
        "keys, text quoted verbatim from another source (a quotation, a cited title, a test input "
        "that is meant to be wrong), and non-Korean text."
    ),
}

INSTRUCTIONS = """You are a gate that judges Korean text before an AI coding agent writes it to a file.
You receive the file path, the lines the edit adds that contain Hangul, and the other lines it
adds within {context} lines of them. The nearby lines show the code around the copy, such as a
raw error rendered right below a Korean label; judge them like any other line.

Step 1. Decide which of those lines are in scope. {scope} If no line is in scope, answer
verdict "allow" with no findings.

Step 2. For in-scope lines only, look for expressions that clearly break a specific rule in the
rule text below. Answer "deny" only for clear breaches you can name. When you are unsure,
answer "allow". Style preferences that no rule states are not breaches. Report each clear breach
separately: when the same rule is broken in several places, give one finding for each of them,
and read every given line to the end.

Each finding must quote the offending expression exactly as it appears in the given lines (an
exact substring, not a paraphrase), name the rule it breaks, and give a corrected wording. Write
"rule" and "fix" in Korean, and follow the rules yourself when you write them. Answer only
through the structured output.

=== Rules: {label} ===
{rules}
"""


def parse_args(argv):
    parser = argparse.ArgumentParser()
    parser.add_argument("--rules", required=True)
    parser.add_argument("--section")
    parser.add_argument("--scope", choices=sorted(SCOPES), required=True)
    parser.add_argument("--label", default="규칙 판정")
    parser.add_argument("--model", default="claude-sonnet-5-6")
    parser.add_argument("--effort", default="medium")
    return parser.parse_args(argv)


def read_stdin():
    try:
        return sys.stdin.buffer.read()
    except Exception:
        return b""


def read_payload(raw):
    try:
        return json.loads(raw.decode("utf-8", errors="replace")) if raw else None
    except Exception:
        return None


def emit(obj):
    sys.stdout.buffer.write(json.dumps(obj, ensure_ascii=False).encode("utf-8"))
    sys.stdout.buffer.write(b"\n")


def same_path(first, second):
    return os.path.normcase(os.path.realpath(first)) == os.path.normcase(os.path.realpath(second))


def installed_root(own_root):
    """own_root가 플러그인 캐시에 남은 옛 판이면 installed_plugins.json에 적힌 설치 판의 루트를 돌려준다.

    캐시는 plugins/cache/<마켓플레이스>/<플러그인>/<판> 꼴이고, 목록에서는 <플러그인>@<마켓플레이스>로 찾는다.
    own_root가 설치 판 가운데 하나이거나, 캐시 밖에 있거나(로컬 훅), 목록을 읽지 못하면 None을 돌려준다.
    범위(scope)마다 설치 판이 따로 있으면 user 범위의 판을 고른다.
    """
    plugin_dir = os.path.dirname(own_root)
    marketplace_dir = os.path.dirname(plugin_dir)
    cache_dir = os.path.dirname(marketplace_dir)
    plugins_dir = os.path.dirname(cache_dir)
    if os.path.basename(cache_dir) != "cache" or os.path.basename(plugins_dir) != "plugins":
        return None
    key = os.path.basename(plugin_dir) + "@" + os.path.basename(marketplace_dir)
    try:
        with open(os.path.join(plugins_dir, "installed_plugins.json"), encoding="utf-8-sig") as handle:
            entries = json.load(handle)["plugins"][key]
    except (OSError, ValueError, LookupError, TypeError):
        return None
    # 항목이 목록이 아니라 객체 하나면 그 하나만 본다.
    entries = [entries] if isinstance(entries, dict) else entries
    if not isinstance(entries, list):
        return None
    installs = [entry for entry in entries if isinstance(entry, dict) and isinstance(entry.get("installPath"), str)]
    installs = [entry for entry in installs if entry["installPath"]]
    try:
        if not installs or any(same_path(entry["installPath"], own_root) for entry in installs):
            return None
    except (OSError, ValueError):
        # 경로에 NUL 같은 글자가 있으면 realpath가 ValueError를 낸다.
        return None
    installs.sort(key=lambda entry: entry.get("scope") != "user")
    return installs[0]["installPath"]


def forward_command(argv):
    """이 스크립트가 플러그인 캐시의 옛 판이면 설치 판의 같은 스크립트를 실행할 명령과 환경을 돌려준다.

    이 스크립트와 argv 가운데 이 판의 폴더 안을 가리키는 경로는 설치 판의 같은 경로로 바꾼다. --이름=값 꼴이면
    값만 본다. 넘기지 않을 때나 바꾼 경로가 설치 판에 없을 때는 (None, None)을 돌려준다.
    """
    if os.environ.get(FORWARD_ENV):
        return None, None
    script = os.path.abspath(__file__)
    own_root = os.path.dirname(os.path.dirname(script))
    target_root = installed_root(own_root)
    if not target_root:
        return None, None
    prefix = os.path.normcase(os.path.normpath(own_root)) + os.sep
    command = [sys.executable]
    for arg in [script, *argv]:
        name, equals, value = arg.partition("=") if arg.startswith("--") else ("", "", arg)
        normalized = os.path.normpath(value)
        if os.path.normcase(normalized).startswith(prefix):
            value = os.path.join(target_root, normalized[len(prefix) :])
            if not os.path.exists(value):
                return None, None
        command.append(name + equals + value)
    return command, dict(os.environ, CLAUDE_PLUGIN_ROOT=target_root, **{FORWARD_ENV: "1"})


def forward_to_installed(argv):
    """이 스크립트가 플러그인 캐시의 옛 판이면 설치 판의 같은 스크립트를 대신 실행한다.

    (종료 코드, 읽은 표준 입력)을 돌려준다. 표준 입력은 넘길 때만 읽어 자식 프로세스에 그대로 전달하고, 표준
    출력과 표준 오류는 자식 프로세스와 함께 쓴다. 종료 코드가 None이면 이 판의 코드가 그대로 돌아야 한다. 넘기지
    않을 때, 자식 프로세스를 띄우지 못할 때, 설치 판이 인자를 받지 않을 때가 그렇다.
    """
    command, env = forward_command(argv)
    if not command:
        return None, None
    raw = read_stdin()
    try:
        code = subprocess.run(command, input=raw, env=env).returncode
    except (OSError, ValueError):
        return None, raw
    # 이 스크립트가 2로 끝나는 것은 argparse가 인자를 받지 않았을 때뿐인데, Claude Code는 종료 코드 2를 받으면
    # 편집을 막는다. 설치 판이 옛 판의 hooks.json이 주는 인자를 받지 않는 것이니 이 판의 코드로 돌아온다.
    if code == 2:
        return None, raw
    # 신호로 끝난 자식은 음수 종료 코드를 돌려주므로 1로 바꾼다.
    return (code if code >= 0 else 1), raw


def repo_root(path):
    """path가 든 git 저장소의 루트를 돌려준다. .git이 디렉터리든 파일이든 상관없고, 없으면 None이다."""
    current = os.path.dirname(path)
    while not os.path.exists(os.path.join(current, ".git")):
        parent = os.path.dirname(current)
        if parent == current:
            return None
        current = parent
    return current


def bracket_regex(pattern, index):
    """pattern[index]부터 이어지는 [...]의 안쪽을 정규식으로 바꾸고, 닫는 ] 다음 위치와 함께 돌려준다.

    git의 wildmatch.c와 같은 규칙을 따른다. 집합이 닫히지 않았거나 모르는 [:이름:]이 있으면
    (None, 0)을 돌려준다.
    """
    negate = pattern[index : index + 1] in ("!", "^")
    index += negate
    members = []
    previous = None
    first = True
    while index < len(pattern):
        char = pattern[index]
        index += 1
        if char == "]" and not first:
            body = "(?:" + "|".join(members) + ")"
            return ("(?!/)(?!" + body + ")." if negate else "(?!/)" + body), index
        first = False
        if char == "\\":
            if index == len(pattern):
                return None, 0
            char = pattern[index]
            index += 1
            members.append(re.escape(char))
        elif char == "-" and previous is not None and index < len(pattern) and pattern[index] != "]":
            last = pattern[index]
            index += 1
            if last == "\\":
                if index == len(pattern):
                    return None, 0
                last = pattern[index]
                index += 1
            if previous <= last:
                members.append("[" + re.escape(previous) + "-" + re.escape(last) + "]")
            # 범위 바로 뒤의 -는 다시 범위를 만들지 않는다.
            char = None
        elif char == "[" and pattern[index : index + 1] == ":":
            close = pattern.find("]", index + 1)
            if close < 0:
                return None, 0
            if close > index + 1 and pattern[close - 1] == ":":
                name = pattern[index + 1 : close - 1]
                if name not in POSIX_CLASSES:
                    return None, 0
                members.append("[" + POSIX_CLASSES[name] + "]")
                index = close + 1
                char = None
            else:
                members.append(re.escape(char))
        else:
            members.append(re.escape(char))
        previous = char
    return None, 0


def wildmatch_regex(pattern):
    """git wildmatch의 WM_PATHNAME 패턴을 정규식으로 바꾼다. 패턴이 깨졌으면 아무것에도 맞지 않는다."""
    pieces = []
    index = 0
    while index < len(pattern):
        char = pattern[index]
        index += 1
        if char == "\\":
            if index == len(pattern):
                return NOTHING
            pieces.append(re.escape(pattern[index]))
            index += 1
        elif char == "?":
            pieces.append("[^/]")
        elif char == "[":
            piece, index = bracket_regex(pattern, index)
            if piece is None:
                return NOTHING
            pieces.append(piece)
        elif char == "*":
            start = index - 1
            while index < len(pattern) and pattern[index] == "*":
                index += 1
            # **는 앞이 패턴 처음이나 /이고 뒤가 패턴 끝이나 /일 때만 디렉터리를 몇 단계든 넘는다.
            if (
                index - start > 1
                and (start == 0 or pattern[start - 1] == "/")
                and (index == len(pattern) or pattern[index] == "/")
            ):
                if index == len(pattern):
                    pieces.append(".*")
                else:
                    pieces.append("(?:.*/)?")
                    index += 1
            else:
                pieces.append("[^/]*")
        else:
            pieces.append(re.escape(char))
    return "".join(pieces)


def trim_trailing_spaces(line):
    """git처럼 줄 끝의 공백을 지우되 \\ 뒤의 공백은 남긴다."""
    cut = None
    index = 0
    while index < len(line):
        if line[index] == " ":
            cut = index if cut is None else cut
        else:
            if line[index] == "\\":
                index += 1
            cut = None
        index += 1
    return line if cut is None else line[:cut]


def load_hookignore(root):
    """root/.hookignore를 (정규식, 부정, 디렉터리 전용, 이름만 비교) 목록으로 읽는다."""
    try:
        with open(os.path.join(root, HOOKIGNORE), encoding="utf-8-sig", errors="replace", newline="") as handle:
            text = handle.read()
    except OSError:
        return []
    flags = re.DOTALL | (re.IGNORECASE if IGNORECASE else 0)
    patterns = []
    for line in text.split("\n"):
        if not line or line.startswith("#"):
            continue
        line = trim_trailing_spaces(line[:-1] if line.endswith("\r") else line)
        negate = line.startswith("!")
        line = line[negate:]
        dir_only = line.endswith("/")
        line = line[:-1] if dir_only else line
        if not line:
            continue
        basename_only = "/" not in line
        if basename_only:
            source = wildmatch_regex(line)
        else:
            line = line[1:] if line.startswith("/") else line
            # git은 첫 와일드카드 앞까지를 글자 그대로 비교하고 나머지만 wildmatch에 넘긴다.
            # 그래서 그 바로 뒤의 **는 패턴 처음에 있는 것으로 친다(b**/c가 bc에 맞는다).
            literal = len(re.match(r"[^*?\[\\]*", line).group())
            source = re.escape(line[:literal]) + wildmatch_regex(line[literal:])
        patterns.append((re.compile(source, flags), negate, dir_only, basename_only))
    return patterns


def hookignore_match(relative, is_dir, patterns):
    """저장소 루트 기준 경로 하나를 패턴 목록에 대 보고, 마지막으로 맞은 패턴에 따라 제외 여부를 정한다."""
    excluded = False
    name = relative.rsplit("/", 1)[-1]
    for regex, negate, dir_only, basename_only in patterns:
        if (is_dir or not dir_only) and regex.fullmatch(name if basename_only else relative):
            excluded = not negate
    return excluded


def hookignored(path, cwd):
    """path가 그 저장소 루트의 .hookignore에 걸리는지 돌려준다.

    git과 같이 상위 디렉터리가 제외되면 그 안의 파일은 !로 다시 넣을 수 없다.
    """
    base = cwd if isinstance(cwd, str) and cwd else os.getcwd()
    path = os.path.abspath(os.path.join(base, path))
    root = repo_root(path)
    if root is None:
        return False
    try:
        relative = os.path.relpath(path, root).replace(os.sep, "/")
    except ValueError:
        return False
    patterns = load_hookignore(root)
    if not patterns or relative == ".." or relative.startswith("../"):
        return False
    parts = relative.split("/")
    for end in range(1, len(parts)):
        if hookignore_match("/".join(parts[:end]), True, patterns):
            return True
    return hookignore_match(relative, False, patterns)


def skipped_path(path, scope):
    norm = os.path.normcase(os.path.abspath(path))
    for root in (os.path.join(HOME, ".claude"), os.path.join(HOME, ".codex")):
        if norm.startswith(os.path.normcase(root) + os.sep):
            return True
    name = os.path.basename(path).lower()
    parts = {part.lower() for part in re.split(r"[\\/]", path)}
    if ".git" in parts or name in LOCKFILES:
        return True
    if scope == "copy":
        # 에이전트에게 주는 지침 파일은 사용자가 읽는 글이 아니다. 나머지 마크다운은 모델이 가린다.
        if name.endswith(MD_SUFFIXES) and (name in AGENT_FILES or parts & {".claude", "skills"}):
            return True
        if parts & TEST_DIRS or parts & {".github", ".superloopy"} or TEST_NAME.search(name):
            return True
    return False


def added_lines(tool, tool_input, path):
    """이전에 없던 새 줄 가운데 한글이 든 줄과 그 앞뒤 CONTEXT줄 안의 줄을 돌려준다.

    빈 줄은 뺀다. 한글이 든 새 줄이 없으면 빈 목록을 돌려준다.
    """
    pairs = []
    if tool == "Write":
        old = ""
        try:
            with open(path, encoding="utf-8", errors="replace") as handle:
                old = handle.read()
        except OSError:
            pass
        pairs.append((old, str(tool_input.get("content") or "")))
    elif tool == "Edit":
        pairs.append((str(tool_input.get("old_string") or ""), str(tool_input.get("new_string") or "")))
    elif tool == "MultiEdit":
        for edit in tool_input.get("edits") or []:
            if isinstance(edit, dict):
                pairs.append((str(edit.get("old_string") or ""), str(edit.get("new_string") or "")))
    lines = []
    for old, new in pairs:
        before = set(old.splitlines())
        new_lines = new.splitlines()
        fresh = [i for i, line in enumerate(new_lines) if line.strip() and line not in before]
        near = set()
        for i in fresh:
            if HANGUL.search(new_lines[i]):
                near.update(range(i - CONTEXT, i + CONTEXT + 1))
        lines.extend(new_lines[i] for i in fresh if i in near)
    return lines


def load_rules(path, section):
    try:
        with open(os.path.expanduser(path), encoding="utf-8") as handle:
            text = handle.read()
    except OSError:
        return ""
    if not section:
        return text
    lines = text.splitlines()
    level = len(section) - len(section.lstrip("#"))
    for start, line in enumerate(lines):
        if line.strip() == section.strip():
            for end in range(start + 1, len(lines)):
                heading = re.match(r"^(#+)\s", lines[end])
                if heading and len(heading.group(1)) <= level:
                    return "\n".join(lines[start:end])
            return "\n".join(lines[start:])
    return ""


def judge(args, path, lines, rules):
    claude = shutil.which("claude")
    if not claude:
        return None, "claude 실행 파일을 PATH에서 찾지 못했습니다"
    body = "\n".join(lines)
    truncated = len(body) > MAX_CHARS
    body = body[:MAX_CHARS]
    prompt = (
        "=== Text to judge ===\nFile: "
        + path
        + "\nAdded lines with Hangul and the added lines near them"
        + (" (truncated)" if truncated else "")
        + ":\n"
        + body
    )
    command = [
        claude,
        "-p",
        "--model",
        args.model,
        "--effort",
        args.effort,
        "--tools",
        "",
        "--setting-sources",
        "local",
        "--strict-mcp-config",
        "--no-session-persistence",
        "--output-format",
        "json",
        "--json-schema",
        json.dumps(SCHEMA),
    ]
    # 규칙은 시스템 프롬프트로, 판정할 글은 표준 입력으로 나누어 보낸다. 프롬프트 캐시는 앞부분이 같은 요청끼리만
    # 재사용되므로, 둘을 한 메시지로 보내면 글이 바뀔 때마다 규칙 전체를 캐시에 새로 쓰고 한 번도 읽지 못한다.
    # 규칙은 Windows 명령줄 한도(32767자)를 넘을 수 있어 인자가 아니라 파일로 전달한다.
    rules_file = None
    try:
        descriptor, rules_file = tempfile.mkstemp(prefix="korean-judge-", suffix=".txt")
        with os.fdopen(descriptor, "w", encoding="utf-8", newline="\n") as handle:
            handle.write(rules)
        result = subprocess.run(
            [*command, "--system-prompt-file", rules_file],
            input=prompt.encode("utf-8"),
            capture_output=True,
            timeout=JUDGE_TIMEOUT,
            cwd=tempfile.gettempdir(),
            env=dict(os.environ, **{GUARD_ENV: "1"}),
        )
    except subprocess.TimeoutExpired:
        return None, "판정이 " + str(JUDGE_TIMEOUT) + "초 안에 끝나지 않았습니다"
    except OSError as error:
        return None, "판정 모델을 실행하지 못했습니다: " + str(error)
    finally:
        if rules_file:
            with contextlib.suppress(OSError):
                os.unlink(rules_file)
    try:
        reply = json.loads(result.stdout.decode("utf-8", errors="replace"))
    except Exception:
        tail = result.stderr.decode("utf-8", errors="replace")[-300:]
        return None, "판정 결과를 읽지 못했습니다(종료 코드 " + str(result.returncode) + "): " + tail
    verdict = reply.get("structured_output") if isinstance(reply, dict) else None
    if not isinstance(reply, dict) or reply.get("is_error") or not isinstance(verdict, dict):
        detail = reply.get("result") or reply.get("subtype") if isinstance(reply, dict) else reply
        return None, "판정 모델이 오류를 돌려주었습니다: " + str(detail)[:300]
    return verdict, None


def main(argv):
    if os.environ.get(GUARD_ENV):
        return 0
    forwarded, raw = forward_to_installed(argv)
    if forwarded is not None:
        return forwarded
    args = parse_args(argv)
    payload = read_payload(read_stdin() if raw is None else raw)
    if not isinstance(payload, dict) or payload.get("tool_name") not in ("Write", "Edit", "MultiEdit"):
        return 0
    tool_input = payload.get("tool_input") or {}
    path = str(tool_input.get("file_path") or "")
    if not path or skipped_path(path, args.scope) or hookignored(path, payload.get("cwd")):
        return 0
    lines = added_lines(payload["tool_name"], tool_input, path)
    if not lines:
        return 0

    rule_text = load_rules(args.rules, args.section)
    if not rule_text:
        emit({"systemMessage": args.label + ": 규칙 원문(" + args.rules + ")을 읽지 못해 판정 없이 통과했습니다."})
        return 0
    rules = (
        INSTRUCTIONS.replace("{scope}", SCOPES[args.scope])
        .replace("{context}", str(CONTEXT))
        .replace("{label}", args.label)
        .replace("{rules}", rule_text)
    )

    verdict, error = judge(args, path, lines, rules)
    if error:
        emit({"systemMessage": args.label + "을 하지 못해 이 편집은 판정 없이 통과했습니다. 사유: " + error})
        return 0
    if verdict.get("verdict") != "deny":
        return 0

    added = "\n".join(lines)
    findings = [
        item
        for item in verdict.get("findings") or []
        if isinstance(item, dict) and str(item.get("quote") or "").strip() and str(item.get("quote")).strip() in added
    ]
    if not findings:
        return 0

    report = ["Deny: 이 규칙에 걸리는 표현입니다. (" + args.label + ", " + args.model + ", effort " + args.effort + ")"]
    for item in findings:
        report.append(
            "- '"
            + str(item["quote"]).strip()
            + "': "
            + str(item.get("rule") or "").strip()
            + " → "
            + str(item.get("fix") or "").strip()
        )
    report.append("고쳐 쓴 뒤 다시 편집하십시오. 대상 파일: " + path)
    emit(
        {
            "hookSpecificOutput": {
                "hookEventName": "PreToolUse",
                "permissionDecision": "deny",
                "permissionDecisionReason": "\n".join(report),
            }
        }
    )
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
