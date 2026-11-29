"""Verify upstream releases and prepare a bounded adoption commit for the integrator."""
import argparse
import base64
import hashlib
import json
import os
from pathlib import Path
import re
import shutil
import stat
import subprocess
import sys
import tempfile
import zipfile

FRONT = 'cmd/dinah-desktop/frontend/'
RECORD = FRONT + 'upstream-releases.json'
CONTENT = 'docs/design/content-applets.md'
DIGEST_TEST = 'cmd/dinah-desktop/yavc_release_test.go'
NOTICES = ('THIRD-PARTY-NOTICES.md', FRONT + 'third-party-notices.json')
REPOS = {'pudl': 'paulmooreparks/pudl', 'yavc': 'paulmooreparks/yavc.app'}
MAX_TOTAL = 512 * 1024 * 1024
MAX_FILE = 256 * 1024 * 1024


def need(condition, reason):
    if not condition:
        raise ValueError(reason)


def run(args, cwd=None, env=None):
    result = subprocess.run([str(a) for a in args], cwd=cwd, env=env, capture_output=True,
                            creationflags=subprocess.CREATE_NO_WINDOW if os.name == 'nt' else 0, timeout=300)
    need(result.returncode == 0, ' '.join(str(a) for a in args[:5]) + ' failed: ' + (result.stderr or result.stdout).decode('utf-8', errors='replace').strip())
    return result.stdout


def git(root, *args):
    return run(['git', '-C', root, *args]).decode('utf-8').strip()


def pairs(items):
    out = {}
    for key, value in items:
        need(key not in out, 'Duplicate JSON key: ' + key)
        out[key] = value
    return out


def load(data):
    need(len(data) <= 8 * 1024 * 1024, 'JSON exceeds the limit')
    return json.loads(data.decode('utf-8-sig'), object_pairs_hook=pairs,
                      parse_constant=lambda _: need(False, 'Invalid JSON number'))


def sha(data):
    return hashlib.sha256(data).hexdigest()


def hash_file(file):
    with file.open('rb') as stream:
        return hashlib.file_digest(stream, 'sha256').hexdigest()


def version(value):
    need(isinstance(value, str) and re.fullmatch(r'\d+\.\d+\.\d+', value), 'Expected a stable x.y.z version')
    return tuple(map(int, value.split('.')))


def safe(name):
    need(isinstance(name, str) and name and not any(ord(c) < 32 or c in '\\:<>"|?*' for c in name), 'Unsafe archive path')
    parts = name.split('/')
    need(all(p and p not in ('.', '..') and not p.endswith(('.', ' ')) and not re.fullmatch(r'(?i)(con|prn|aux|nul|com[1-9]|lpt[1-9])(?:\..*)?', p) for p in parts), 'Nonportable archive path: ' + name)
    return name


def api(endpoint, missing=False):
    result = subprocess.run(['gh', 'api', '--include', endpoint], capture_output=True,
                            creationflags=subprocess.CREATE_NO_WINDOW if os.name == 'nt' else 0)
    raw = result.stdout.decode('utf-8').replace('\r\n', '\n')
    header, separator, body = raw.partition('\n\n')
    match = re.match(r'HTTP/\S+ (\d+)', header)
    need(match and separator, 'Cannot read the GitHub API response')
    status = int(match[1])
    if missing and status == 404:
        return None
    need(status == 200 and result.returncode == 0, 'GitHub API verification failed (HTTP ' + str(status) + ')')
    return load(body.encode('utf-8'))


def tag_commit(repo, tag):
    obj = api('repos/' + repo + '/git/ref/tags/' + tag)['object']
    for _ in range(8):
        if obj['type'] == 'commit':
            need(re.fullmatch(r'[0-9a-f]{40}', obj['sha']), 'Invalid tag commit')
            return obj['sha']
        need(obj['type'] == 'tag', 'Tag does not resolve to a commit')
        obj = api('repos/' + repo + '/git/tags/' + obj['sha'])['object']
    raise ValueError('Too many annotated tag layers')


def attestation(required, present, verify):
    if present:
        verify()
        return 'verified'
    need(not required, 'Required GitHub attestation is missing')
    return 'not published'


def attest(file, repo, tag, commit, required):
    found = api('repos/' + repo + '/attestations/sha256:' + hash_file(file), missing=True)
    if found is not None:
        need(isinstance(found, dict) and isinstance(found.get('attestations'), list), 'Malformed attestation API response')
    present = found is not None and bool(found['attestations'])
    def verify():
        args = ['gh', 'attestation', 'verify', file, '--hostname', 'github.com', '--repo', repo,
                '--source-ref', ('refs/heads/main' if repo == REPOS['pudl'] else 'refs/tags/' + tag), '--source-digest', commit,
                '--cert-oidc-issuer', 'https://token.actions.githubusercontent.com',
                '--predicate-type', 'https://slsa.dev/provenance/v1']
        if repo == REPOS['pudl']:
            args += ['--signer-workflow', repo + '/.github/workflows/release-attest.yml', '--deny-self-hosted-runners']
        if repo == REPOS['yavc']:
            args += ['--cert-identity', 'https://github.com/' + repo + '/.github/workflows/content-release.yml@refs/tags/' + tag]
        run(args)
    return attestation(required, present, verify)


def release(repo, tag):
    result = load(run(['gh', 'release', 'view', tag, '--repo', repo, '--json', 'tagName,isDraft,isPrerelease,url,assets']))
    need(result['tagName'] == tag and not result['isDraft'] and not result['isPrerelease'], 'Release must be published and stable')
    return result


def asset(meta, name, folder):
    matches = [a for a in meta['assets'] if a['name'] == name]
    need(len(matches) == 1, 'Release asset missing or duplicated: ' + name)
    entry = matches[0]
    need(0 < entry['size'] <= MAX_TOTAL, 'Release asset exceeds the limit')
    need(re.fullmatch(r'sha256:[0-9a-f]{64}', entry.get('digest') or ''), 'GitHub asset digest is missing: ' + name)
    repo = meta['_repo']
    run(['gh', 'release', 'download', meta['tagName'], '--repo', repo, '--pattern', name, '--dir', folder])
    file = folder / name
    need(file.is_file() and file.stat().st_size == entry['size'] and 'sha256:' + hash_file(file) == entry['digest'], 'GitHub asset digest or length mismatch: ' + name)
    return file


def sums(file, expected):
    found = {}
    for line in file.read_text(encoding='utf-8').splitlines():
        match = re.fullmatch(r'([0-9a-f]{64}) [ *](.+)', line)
        need(match and match[2] not in found, 'Invalid or duplicate checksum entry')
        found[match[2]] = match[1]
    need(found == expected, 'Published checksum differs from downloaded assets')


def inventory(files):
    need(isinstance(files, list) and 0 < len(files) <= 10000, 'Invalid manifest file count')
    found, aliases, total = {}, set(), 0
    for row in files:
        name = safe(row['path'])
        need(name not in found and name.casefold() not in aliases, 'Duplicate manifest path')
        need(type(row['bytes']) is int and 0 <= row['bytes'] <= MAX_FILE and re.fullmatch(r'[0-9a-f]{64}', row['sha256']), 'Invalid manifest metadata')
        found[name] = row
        aliases.add(name.casefold())
        total += row['bytes']
    need(total <= MAX_TOTAL, 'Manifest exceeds the size limit')
    return found


def aggregate(files):
    rows = [{k: row[k] for k in ('path', 'bytes', 'sha256')} for row in sorted(files, key=lambda row: row['path'])]
    text = json.dumps(rows, ensure_ascii=False, separators=(',', ':'))
    for char in ('<', '>', '&', '\u2028', '\u2029'):
        text = text.replace(char, '\\u%04x' % ord(char))
    return sha(text.encode('utf-8'))


def unpack(archive, expected, destination, prefix='', extra=None, sri=False):
    seen, aliases, total = set(), set(), 0
    with zipfile.ZipFile(archive) as zipped:
        need(len(zipped.infolist()) <= 20000, 'Archive has too many entries')
        for info in zipped.infolist():
            name = safe(info.filename.rstrip('/'))
            need(name.casefold() not in aliases, 'Duplicate archive path')
            aliases.add(name.casefold())
            mode = info.external_attr >> 16
            need(not stat.S_ISLNK(mode) and not (mode and stat.S_IFMT(mode) not in (0, stat.S_IFREG, stat.S_IFDIR)), 'Archive contains a link or special file')
            need(not info.flag_bits & 1, 'Encrypted archive entry')
            if info.is_dir():
                continue
            need(info.file_size <= MAX_FILE, 'Archive entry exceeds the limit')
            total += info.file_size
            need(total <= MAX_TOTAL, 'Archive exceeds the expanded limit')
            if prefix:
                if not name.startswith(prefix):
                    continue
                name = name[len(prefix):]
            if name == 'manifest.json' and extra is not None:
                need(zipped.read(info) == extra, 'Internal and published manifests differ')
                seen.add(name)
                continue
            need(name in expected and name not in seen, 'Unexpected archive payload: ' + name)
            row = expected[name]
            data = zipped.read(info)
            need(len(data) == row['bytes'] and sha(data) == row['sha256'], 'Archive file differs from manifest: ' + name)
            if sri:
                need(row.get('integrity') == 'sha384-' + base64.b64encode(hashlib.sha384(data).digest()).decode('ascii'), 'SHA-384 mismatch: ' + name)
            target = destination / name
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes(data)
            seen.add(name)
    need(seen == set(expected) | ({'manifest.json'} if extra is not None else set()), 'Archive is missing manifest files')


def tree_rows(root, omit=()):
    rows = []
    for file in sorted(root.rglob('*')):
        need(not file.is_symlink(), 'Vendor tree contains a symbolic link')
        if file.is_file():
            rel = file.relative_to(root).as_posix()
            if rel not in omit:
                rows.append({'path': rel, 'bytes': file.stat().st_size, 'sha256': hash_file(file)})
    return rows


def pin(pudl, bundled):
    need(version(pudl)[:2] == version(bundled)[:2], 'PUDL major.minor differs from the applet release pin')


def prepare(library, requested, root, scratch, records, paired=False, pudl_payload=None):
    repo, tag = REPOS[library], 'v' + requested
    meta = release(repo, tag); meta['_repo'] = repo
    commit = tag_commit(repo, tag)
    payload = scratch / 'payload'; payload.mkdir()
    if library == 'pudl':
        manifest_file = asset(meta, 'pudl-' + requested + '-dist-manifest.json', scratch)
        manifest = load(manifest_file.read_bytes())
        need(manifest['version'] == requested and manifest['tag'] == tag and manifest['commit'] == commit, 'PUDL tag/manifest pin mismatch')
        listed = inventory(manifest['files'])
        need(all(name.startswith('dist/') for name in listed), 'PUDL manifest contains a nondistribution path')
        archive = asset(meta, 'pudl-' + requested + '.zip', scratch)
        checksum = asset(meta, archive.name + '.sha256', scratch)
        sums(checksum, {archive.name: hash_file(archive)})
        status = attest(archive, repo, tag, commit, records['pudlAttestationRequired'])
        manifest_status = attest(manifest_file, repo, tag, commit, records['pudlAttestationRequired'] or status == 'verified')
        need(status == manifest_status, 'PUDL must attest both archive and distribution manifest')
        expected = {name[5:]: row for name, row in listed.items()}
        unpack(archive, expected, payload, prefix='pudl-' + requested + '/dist/', sri=True)
        if not paired:
            pin(requested, records['yavc']['pudlVersion'])
        (payload / 'VERSION').write_bytes((requested + '\n').encode('utf-8'))
        need(aggregate(tree_rows(payload, ('VERSION',))) == aggregate([dict(row, path=name) for name, row in expected.items()]), 'Extracted distribution differs')
        records['pudlAttestationRequired'] |= status == 'verified'
        old = aggregate(tree_rows(root / (FRONT + 'pudl'), ('VERSION',)))
        new = aggregate(tree_rows(payload, ('VERSION',)))
        records['pudl'] = {'version': requested, 'commit': commit, 'manifestSha256': hash_file(manifest_file), 'archiveSha256': hash_file(archive), 'attestation': status}
        return payload, old, new, status, meta, commit
    record_file = asset(meta, 'yavc-release-' + tag + '.json', scratch)
    release_record = load(record_file.read_bytes())
    need(release_record['schema'] == 1 and release_record['version'] == tag and release_record['commit'] == commit, 'Applet release record/tag mismatch')
    checksum_record = asset(meta, record_file.name + '.sha256', scratch)
    sums(checksum_record, {record_file.name: hash_file(record_file)})
    attest(record_file, repo, tag, commit, True)
    package = release_record['packages']['full']
    archive = asset(meta, 'yavc-content-' + tag + '.zip', scratch)
    manifest_file = asset(meta, 'yavc-content-' + tag + '.manifest.json', scratch)
    checksum = asset(meta, 'yavc-content-' + tag + '.sha256', scratch)
    need(package['fileName'] == archive.name and package['manifestFileName'] == manifest_file.name and package['sha256'] == hash_file(archive) and package['manifestSha256'] == hash_file(manifest_file) and package['size'] == archive.stat().st_size, 'Applet package differs from release record')
    sums(checksum, {archive.name: hash_file(archive), manifest_file.name: hash_file(manifest_file)})
    status = attest(archive, repo, tag, commit, True)
    manifest = load(manifest_file.read_bytes()); listed = inventory(manifest['files'])
    need(manifest['kind'] == 'portable-content-release-set' and manifest['version'] == 1 and manifest.get('profile', 'full') == 'full', 'Unsupported applet manifest')
    need(aggregate(manifest['files']) == manifest['digest'] == package['contentDigest'] and len(listed) == package['fileCount'], 'Applet aggregate digest mismatch')
    unpack(archive, listed, payload, extra=manifest_file.read_bytes())
    pudl_version = release_record['pudl']['version']; pin(records['pudl']['version'], pudl_version)
    if paired:
        need(records['pudl']['version'] == pudl_version, 'Combined adoption requires the exact bundled PUDL version')
    if records['pudl']['version'] == pudl_version:
        current = {r['path']: r for r in tree_rows(pudl_payload if paired else root / (FRONT + 'pudl'), ('VERSION',))}
        packaged = {name[5:]: dict(row, path=name[5:]) for name, row in listed.items() if name.startswith('pudl/')}
        need(current == packaged, 'Equal PUDL versions require identical distribution bytes')
        if paired:
            need(all((pudl_payload / name).read_bytes() == (payload / 'pudl' / name).read_bytes() for name in current),
                 'Combined PUDL payload bytes differ')
    (payload / 'manifest.json').write_bytes(manifest_file.read_bytes())
    old = records['yavc']['digest']; new = manifest['digest']
    for file in list(payload.iterdir()):
        if file.name not in ('content', 'support', 'LICENSE', 'manifest.json'):
            need(file.name in ('pudl', 'lab', 'workspace-lab', 'go.mod', 'go.sum'), 'Unexpected applet release root')
            if file.is_dir():
                # Every target was just created below the private extraction root.
                need(file.resolve().is_relative_to(payload.resolve()), 'Unsafe private extraction target')
                shutil.rmtree(file)
            else:
                file.unlink()
    records['yavc'] = {'version': requested, 'pudlVersion': pudl_version, 'digest': new, 'commit': commit, 'recordSha256': hash_file(record_file), 'attestation': status}
    return payload, old, new, status, meta, commit


def allowed(name):
    return name.startswith((FRONT + 'pudl/', 'internal/web/static/pudl/', FRONT + 'yavc/')) or name in {
        RECORD, FRONT + 'PUDL.md', FRONT + 'YAVC.md', CONTENT, DIGEST_TEST, *NOTICES}


def preflight(root):
    need(Path(git(root, 'rev-parse', '--show-toplevel')).resolve() == root, 'Run from the repository root')
    need(git(root, 'branch', '--show-current') == 'master', 'Adoption requires master')
    head = git(root, 'rev-parse', 'HEAD')
    need(head == git(root, 'rev-parse', 'origin/master'), 'master must equal origin/master')
    need(not git(root, 'status', '--porcelain', '--untracked-files=no'), 'Tracked checkout and index must be clean')
    need('module studio\n' in (root / 'go.mod').read_text(encoding='utf-8'), 'This is not the expected application module')
    for name in git(root, 'ls-files', '--others', '--exclude-standard').splitlines():
        need(not allowed(name), 'Untracked file collides with adoption output: ' + name)
    for name in (FRONT + 'pudl', 'internal/web/static/pudl', FRONT + 'yavc'):
        folder = root / name
        need(folder.resolve() == folder and not folder.is_symlink(), 'Vendor folder escapes the checkout')
        for item in folder.rglob('*'):
            need(not item.is_symlink() and item.resolve().is_relative_to(folder.resolve()), 'Vendor tree contains a link')
    for name in (RECORD, FRONT + 'PUDL.md', FRONT + 'YAVC.md', CONTENT, DIGEST_TEST, *NOTICES):
        target = root / name
        need(target.resolve() == target, 'Release record path contains a link')
    return head


def read_records(root):
    records = load((root / RECORD).read_bytes())
    need(records['schema'] == 1 and type(records['pudlAttestationRequired']) is bool, 'Unsupported adoption policy record')
    need(records['pudl']['version'] == (root / (FRONT + 'pudl/VERSION')).read_text().strip(), 'PUDL pin and adoption record differ')
    manifest = load((root / (FRONT + 'yavc/manifest.json')).read_bytes())
    need(records['yavc']['digest'] == manifest['digest'], 'Applet pin and adoption record differ')
    need(re.search(r'const yavcReleaseDigest = "' + re.escape(manifest['digest']) + r'"', (root / DIGEST_TEST).read_text()), 'Applet test digest differs from the pin')
    version(records['pudl']['version']); version(records['yavc']['version']); version(records['yavc']['pudlVersion'])
    pins = re.findall(r'(?m)^\| PUDL \| ([0-9]+\.[0-9]+\.[0-9]+)[, |]', (root / (FRONT + 'YAVC.md')).read_text())
    need(pins == [records['yavc']['pudlVersion']], 'Applet PUDL record differs from the tracked release pin')
    return records


def replace_tree(target, source, staging_root):
    # This function is used only inside the newly created private staging tree.
    need(target.resolve().is_relative_to(staging_root.resolve()), 'Unsafe staging target')
    if target.exists():
        shutil.rmtree(target)
    shutil.copytree(source, target)


def managed(file, text):
    old = file.read_text(encoding='utf-8')
    block = '<!-- upstream-adoption:start -->\n' + text + '\n<!-- upstream-adoption:end -->'
    pattern = r'<!-- upstream-adoption:start -->.*?<!-- upstream-adoption:end -->'
    if re.search(pattern, old, flags=re.S):
        old = re.sub(pattern, lambda _: block, old, flags=re.S)
    else:
        heading, rest = old.split('\n', 1)
        old = heading + '\n\n' + block + '\n' + rest
    file.write_text(old, encoding='utf-8', newline='\n')


def write_records(stage, records, library, requested, meta, commit, status, new_digest):
    (stage / RECORD).write_text(json.dumps(records, indent=2) + '\n', encoding='utf-8')
    note = ('The current ' + ('PUDL' if library == 'pudl' else 'Yavc.App') + ' release is [' + requested + '](' + meta['url'] + '), source commit `' + commit + '`.\n\n'
            'The downloaded release assets and all shipped payload files were verified before this adoption. GitHub attestation: ' + status + '.\n\n'
            'The authoritative version, provenance and attestation requirement are recorded in `upstream-releases.json`. This record reports adoption verification only; product checks and installation are separate.')
    managed(stage / (FRONT + ('PUDL.md' if library == 'pudl' else 'YAVC.md')), note)
    if library == 'yavc':
        file = stage / DIGEST_TEST
        text, count = re.subn(r'const yavcReleaseDigest = "[0-9a-f]{64}"', 'const yavcReleaseDigest = "' + new_digest + '"', file.read_text())
        need(count == 1, 'Cannot locate the unique applet release-test pin')
        file.write_text(text, encoding='utf-8', newline='\n')
        file = stage / (FRONT + 'YAVC.md')
        text = file.read_text()
        applets = []
        for name in ('editor', 'docs', 'diagrams', 'slides'):
            entry = load((stage / (FRONT + 'yavc/content/' + name + '/applet.json')).read_bytes())
            applets.append(name.title() + ' ' + entry['version'])
        rows = {
            'Release': 'v' + requested + ', commit `' + commit + '`, [release](' + meta['url'] + '); GitHub attestation verified',
            'Manifest digest': '`' + new_digest + '`', 'Applets': ', '.join(applets),
            'PUDL': records['yavc']['pudlVersion'] + ' at applet build; host ' + records['pudl']['version']}
        for key, value in rows.items():
            text, count = re.subn(r'^\| ' + re.escape(key) + r' \|.*$', '| ' + key + ' | ' + value + ' |', text, flags=re.M)
            need(count == 1, 'Cannot locate the unique applet record row: ' + key)
        file.write_text(text, encoding='utf-8', newline='\n')
    managed(stage / (FRONT + 'YAVC.md'), 'The current applet release is v' + records['yavc']['version'] + '. Its bundled PUDL version is ' + records['yavc']['pudlVersion'] + '; the host supplies ' + records['pudl']['version'] + '.\n\nEqual versions require identical PUDL bytes. A patch difference requires the same major and minor versions. Release provenance and attestation status are retained in `upstream-releases.json`; product checks and installation are separate.')
    managed(stage / CONTENT, 'The current portable applet release is v' + records['yavc']['version'] + ', with manifest digest `' + records['yavc']['digest'] + '`.\n\n'
            'The host supplies PUDL ' + records['pudl']['version'] + '; the applet release was built against PUDL ' + records['yavc']['pudlVersion'] + '. Equal versions require identical distribution bytes. A patch difference requires the same major and minor versions.\n\n'
            'See `frontend/YAVC.md`, `frontend/PUDL.md` and `frontend/upstream-releases.json` under `cmd/dinah-desktop` for the release records.')


def stage_updates(root, scratch, updates, records):
    stage = scratch / 'checkout'
    run(['git', 'clone', '--quiet', '--shared', root, stage])
    extension = root.parent / 'dinah-extension-go'
    need(extension.is_dir(), 'The local extension source is required to generate notices')
    need(not git(extension, 'status', '--porcelain', '--untracked-files=no'), 'Extension source has tracked changes')
    run(['git', 'clone', '--quiet', '--shared', extension, scratch / 'dinah-extension-go'])
    all_destinations = []
    for update in updates:
        library, requested, payload, old, new_digest, status, meta, commit, artifact_dir = update
        destinations = (FRONT + 'pudl', 'internal/web/static/pudl') if library == 'pudl' else (FRONT + 'yavc',)
        for name in destinations:
            replace_tree(stage / name, payload, stage)
        if library == 'pudl':
            expected = tree_rows(payload)
            need(all(tree_rows(stage / name) == expected for name in destinations), 'Copied PUDL bundle differs from verified payload')
            manifest = load((artifact_dir / ('pudl-' + requested + '-dist-manifest.json')).read_bytes())
            for destination in destinations:
                for row in manifest['files']:
                    file = stage / destination / row['path'][5:]
                    need('sha384-' + base64.b64encode(hashlib.sha384(file.read_bytes()).digest()).decode('ascii') == row['integrity'], 'Copied PUDL SHA-384 differs')
        else:
            need(tree_rows(stage / destinations[0]) == tree_rows(payload), 'Copied applet bundle differs from verified payload')
        all_destinations.extend(destinations)
    for library, requested, payload, old, new_digest, status, meta, commit, artifact_dir in updates:
        write_records(stage, records, library, requested, meta, commit, status, new_digest)
    run(['git', 'add', '--', *all_destinations, RECORD, CONTENT, DIGEST_TEST, FRONT + 'PUDL.md', FRONT + 'YAVC.md'], cwd=stage)
    env = dict(os.environ, GOPROXY='off', GOTOOLCHAIN='auto', GOFLAGS='-mod=readonly', GOWORK='off')
    run(['go', 'run', './tools/notices'], cwd=stage, env=env)
    run(['git', 'add', '--', *NOTICES], cwd=stage)
    changed = git(stage, 'diff', '--name-only', 'HEAD').splitlines()
    need(all(allowed(name) for name in changed), 'Staged adoption changed an unexpected path')
    run(['git', 'diff', '--cached', '--check'], cwd=stage)
    return stage, changed


def apply_update(root, stage, changed):
    for name in changed:
        safe(name)
        target = root / name
        need(allowed(name) and target.resolve() == target, 'Output escapes the adoption allowlist')
        need(not target.exists() or not target.is_symlink(), 'Output collides with a link')
    for name in changed:
        target, source = root / name, stage / name
        if source.is_file():
            target.parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(source, target)
        elif target.is_file():
            target.unlink()
    actual = git(root, 'diff', '--name-only').splitlines()
    # New files are not part of git diff until the named paths are staged.
    need(all(allowed(name) for name in actual), 'Checkout changed outside the adoption allowlist')
    run(['git', 'add', '-A', '--', *changed], cwd=root)
    staged = git(root, 'diff', '--cached', '--name-only').splitlines()
    need(sorted(staged) == sorted(changed) and all(allowed(name) for name in staged), 'Index differs from the verified adoption')
    run(['git', 'diff', '--cached', '--check'], cwd=root)


def adopt(root, library, requested, yavc_version=None, dry_run=False):
    need((library == 'pudl+yavc') == (yavc_version is not None),
         'YavcVersion is required only for combined adoption')
    head = preflight(root)
    records = read_records(root)
    previous = {name: record['version'] for name, record in records.items() if name in REPOS}
    cli = run(['gh', '--version']).decode('utf-8')
    found = re.match(r'gh version (\d+)\.(\d+)\.(\d+)\b', cli)
    need(found and tuple(map(int, found.groups())) >= (2, 104, 0), 'GitHub CLI 2.104.0 or later is required')
    requests = [('pudl', requested), ('yavc', yavc_version)] if library == 'pudl+yavc' else [(library, requested)]
    for name, value in requests:
        need(version(value) >= version(records[name]['version']), 'Release downgrade refused')
    with tempfile.TemporaryDirectory(prefix='dinah-adopt-') as temporary:
        scratch = Path(temporary)
        updates, peer = [], None
        for name, value in requests:
            artifacts = scratch / name
            artifacts.mkdir()
            payload, old, new, status, meta, source_commit = prepare(
                name, value, root, artifacts, records, paired=library == 'pudl+yavc', pudl_payload=peer)
            updates.append((name, value, payload, old, new, status, meta, source_commit, artifacts))
            if name == 'pudl':
                peer = payload
        stage, changed = stage_updates(root, scratch, updates, records)
        receipt = {'library': library, 'version': requested, 'commit': None, 'files': changed}
        if library == 'pudl+yavc':
            receipt.update(yavcVersion=yavc_version, previous=previous,
                           digestOld={u[0]: u[3] for u in updates}, digestNew={u[0]: u[4] for u in updates},
                           attestation={u[0]: u[5] for u in updates})
        else:
            receipt.update(previous=previous[library], digestOld=old, digestNew=new, attestation=status)
        need(preflight(root) == head, 'Checkout moved during release verification')
        if not dry_run and changed:
            apply_update(root, stage, changed)
            title = ('Adopt PUDL ' + requested + ' and Yavc.App ' + yavc_version if library == 'pudl+yavc'
                     else 'Adopt ' + ('PUDL' if library == 'pudl' else 'Yavc.App') + ' ' + requested)
            body = '\n\n'.join(u[6]['url'] + '\nGitHub attestation: ' + u[5] + '.' for u in updates)
            message = scratch / 'commit.txt'; message.write_text(title + '\n\n' + body + '\n', encoding='utf-8')
            run(['git', 'commit', '--file', message], cwd=root)
            receipt['commit'] = git(root, 'rev-parse', 'HEAD')
        return receipt


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--library', choices=(*REPOS, 'pudl+yavc'), required=True)
    parser.add_argument('--version', required=True)
    parser.add_argument('--yavc-version')
    parser.add_argument('--dry-run', action='store_true')
    args = parser.parse_args()
    root = Path(__file__).resolve().parents[2]
    need(Path.cwd().resolve() == root, 'Run the command from the repository root')
    print(json.dumps(adopt(root, args.library, args.version, args.yavc_version, args.dry_run), separators=(',', ':')))


if __name__ == '__main__':
    try:
        main()
    except (ValueError, KeyError, OSError, zipfile.BadZipFile, subprocess.TimeoutExpired) as error:
        print('Adoption refused: ' + str(error), file=sys.stderr)
        sys.exit(1)
