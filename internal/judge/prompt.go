package judge

const schema = `{"type": "object", "properties": {"verdict": {"type": "string", "enum": ["allow", "deny"]}, "findings": {"type": "array", "items": {"type": "object", "properties": {"quote": {"type": "string"}, "rule": {"type": "string"}, "fix": {"type": "string"}}, "required": ["quote", "rule", "fix"]}}}, "required": ["verdict", "findings"]}`

const copyScope = `In scope means text the rules below govern: words a user interface shows to its users (labels, buttons, descriptions, helper text, tooltips, empty states, dialogs, notifications, toasts, status lines, error messages, installer, landing and login pages, localization catalog entries), the prose of a README, and pages published for users from Markdown or HTML, such as a privacy policy, terms of use, or a help or documentation site. Out of scope: code comments, developer log lines, identifiers, test names and fixtures, commit messages, internal design documents and plans, and anything you cannot tell is shown to users.`

const koreanScope = `In scope means every Korean sentence or phrase written in the file: documents, READMEs, code comments, user-facing strings, messages and notes. Out of scope: identifiers and keys, text quoted verbatim from another source (a quotation, a cited title, a test input that is meant to be wrong), and non-Korean text.`

const gameScope = ` The repository marks this file as part of a game, so text inside the game's fiction is in scope as well: what characters say and think, narration, quest, item and skill text, and the system lines shown around them. The rule text has two parts, and the second part holds the rules for games: it says what a character may say and what belongs to the system. Where the two parts differ about text inside the fiction, the second part decides.`

const instructions = `You are a gate that judges Korean text before an AI coding agent writes it to a file.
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
`

// 기존 훅에서 쓰는 진단 문구를 그대로 둔다.
const (
	missingCLI  = "claude 실행 파일을 PATH에서 찾지 못했습니다"
	timedOut    = "판정이 "
	launchError = "판정 모델을 실행하지 못했습니다: "
	decodeError = "판정 결과를 읽지 못했습니다(종료 코드 "
	modelError  = "판정 모델이 오류를 돌려주었습니다: "
)
