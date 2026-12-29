#!/usr/bin/env python3
"""Scans a tree for secrets and personal data. Reports only the rule, file and line, never the match.

Private strings live outside Git: one case-insensitive literal per line in the file named by JARVIS_PRIVATE_STRINGS.
"""
import ipaddress, math, os, re, sys
from collections import Counter
from pathlib import Path

root = Path(sys.argv[1] if len(sys.argv) > 1 else '.').resolve()
MAX = 1_000_000
BAD_NAMES = re.compile(r'(?i)(^|/)(secrets\.env|runtime\.env|llm\.json|router\.json|puriso\.token|auth|known_hosts[^/]*|id_(rsa|ed25519|ha|su)[^/]*|adbkey[^/]*|credential|identity|bridge\.log)$'
                       r'|\.(onnx|jar|apk|dex|so|wav|zip|tar|gz|whl|log|jsonl|key|p12)$')
RULES = {
    'private_key': r'-----BEGIN [A-Z ]*PRIVATE KEY-----',
    'bearer': r'(?i)\bbearer\s+[A-Za-z0-9._~+/=-]{16,}',
    'basic': r'(?i)\bbasic\s+[A-Za-z0-9+/=]{20,}',
    'provider_key': r'(?i)\b(GIGACHAT_AUTH_KEY|DEEPSEEK_API_KEY|QUASAR_LLM_API_KEY)\s*=\s*["\']?(?!CHANGE_ME)[A-Za-z0-9+/=_-]{8,}',
    'known_token': r'\b(sk-[A-Za-z0-9_-]{16,}|gh[pousr]_[A-Za-z0-9]{20,}|github_pat_\w{20,}|AKIA[0-9A-Z]{16}|AIza[\w-]{30,}|xox[abprs]-[\w-]{10,}|hf_[A-Za-z0-9]{20,}|y0_[\w-]{20,}|eyJ[\w-]{15,}\.[\w-]{10,}\.[\w-]{10,})',
    'json_secret': r'(?i)"(api_key|[a-z_]*token|password|secret|authorization|client_secret)"\s*:\s*"(?!CHANGE_ME|"|/)[^"\s]{16,}"',
    'telegram_token': r'(?<!\d)\d{8,10}:AA[\w-]{33}(?![\w-])',
    'env_secret': r'(?m)^[ \t]*(?:export[ \t]+)?[A-Z][A-Z0-9_]*(?:TOKEN|SECRET|PASSWORD|PASSWD|API_KEY|AUTH_KEY)[ \t]*=[ \t]*["\']?(?!CHANGE_ME)[A-Za-z0-9][A-Za-z0-9+/=_.:-]{7,}["\']?[ \t]*$',
    'yaml_secret': r'(?im)^[ \t-]*(?:password|passwd|token|secret|api_key|client_secret)[ \t]*:[ \t]*["\']?(?!CHANGE_ME|true|false|null)[A-Za-z0-9][^\s,;(){}\[\]]{5,}["\']?[ \t]*$',
    'phone': r'(?<![\w.+-])(?:\+7|8)[ -]?\(?9\d{2}\)?[ -]?\d{3}[ -]?\d{2}[ -]?\d{2}(?![\w.-])',
    'uuid': r'(?i)\b[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-(?!0{12}\b)[0-9a-f]{12}\b',
    'hex32': r'(?<![0-9A-Za-z])[0-9a-fA-F]{32}(?![0-9A-Za-z])',
    'password_hash': r'\$(2[aby]|argon2(id|i|d)|scrypt|6|5|pbkdf2[^$]*)\$[^\s"\']{10,}',
    'ssh_public_key': r'\bssh-(ed25519|rsa) AAAA[A-Za-z0-9+/=]{30,}',
    'mac_address': r'(?i)\b(?:[0-9a-f]{2}:){5}[0-9a-f]{2}\b',
    'home_path': r'/(Users|home)/(?!user\b|root\b)[A-Za-z0-9._-]+/',
    'email': r'(?i)\b[a-z0-9._%+-]+@(?!users\.noreply|example\.)[a-z0-9-]+\.(com|ru|net|org|io)\b',
    'dialogue_log': r'"msg":"native_(route_decision|asr_final)"[^\n]*"text":"[^"]+"',
}
RULES = {k: re.compile(v) for k, v in RULES.items()}
IP = re.compile(r'(?<![\d.])\d{1,3}(?:\.\d{1,3}){3}(?![\d.])')
LONG = re.compile(r'(?<![A-Za-z0-9+/=_-])[A-Za-z0-9+/=_-]{40,}(?![A-Za-z0-9+/=_-])')
DOC = [ipaddress.ip_network(x) for x in ('192.0.2.0/24', '198.51.100.0/24', '203.0.113.0/24')]
CGNAT = ipaddress.ip_network('100.64.0.0/10')
private = []
if os.environ.get('JARVIS_PRIVATE_STRINGS'):
    private = [x.strip().casefold() for x in Path(os.environ['JARVIS_PRIVATE_STRINGS']).read_text().splitlines() if len(x.strip()) > 3]

def entropy(s):
    return -sum(n / len(s) * math.log2(n / len(s)) for n in Counter(s).values())

found, review, files, total, largest = [], [], 0, 0, (0, '')
for path in sorted(root.rglob('*')):
    rel = path.relative_to(root).as_posix()
    if rel.split('/')[0] == '.git' or path.is_dir():
        continue
    if path.is_symlink():
        found.append(('symlink', rel, 0)); continue
    data = path.read_bytes()
    files += 1; total += len(data); largest = max(largest, (len(data), rel))
    if BAD_NAMES.search(rel): found.append(('file_name', rel, 0))
    if len(data) > MAX: found.append(('file_size', rel, 0))
    if data[:4] in (b'\x7fELF', b'PK\x03\x04', b'\xcf\xfa\xed\xfe', b'RIFF'): found.append(('binary', rel, 0))
    text = data.decode('utf-8', 'replace') if b'\0' not in data[:4096] else ''.join(chr(c) if 31 < c < 127 else '\n' for c in data)
    fold = text.casefold()
    for i, s in enumerate(private):
        at = fold.find(s)
        if at >= 0: found.append((f'private_string_{i + 1}', rel, fold.count('\n', 0, at) + 1))
    if path.suffix == '.png':
        if re.search(rb'(tEXt|iTXt|zTXt|eXIf)', data): review.append(('png_metadata', rel, 0))
        continue
    for name, rule in RULES.items():
        for m in rule.finditer(text): found.append((name, rel, text.count('\n', 0, m.start()) + 1))
    for m in IP.finditer(text):
        try: ip = ipaddress.ip_address(m[0])
        except ValueError: continue
        if (ip.is_private or ip in CGNAT and ip != CGNAT[0]) and not (ip.is_loopback or ip.is_unspecified or any(ip in n for n in DOC)): found.append(('lan_ip', rel, text.count('\n', 0, m.start()) + 1))
    if path.suffix not in ('.sum', '.pem', '.svg'):
        for m in LONG.finditer(text):
            s = m[0]
            if not re.fullmatch(r'[0-9a-f]+', s) and '/' not in s and entropy(s) > 4.3:
                review.append(('high_entropy', rel, text.count('\n', 0, m.start()) + 1))

print(f'files={files} bytes={total} largest={largest[0]} {largest[1]} private_strings={len(private)}')
for kind, rows in (('FOUND', found), ('REVIEW', review)):
    for name, rel, line in sorted(set(rows)): print(f'{kind} {name} {rel}:{line}')
print(f'found={len(set(found))} review={len(set(review))}')
sys.exit(1 if found else 0)
