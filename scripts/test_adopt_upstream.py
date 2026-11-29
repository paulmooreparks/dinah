"""Offline checks for the adoption verifier and its write boundaries."""
import importlib.util
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest.mock import patch
import zipfile
sys.dont_write_bytecode = True
spec = importlib.util.spec_from_file_location('adoption', Path(__file__).with_name('lib') / 'adopt_upstream.py')
a = importlib.util.module_from_spec(spec); spec.loader.exec_module(a)

class Verification(unittest.TestCase):
    def test_tracked_pudl_policy_refuses_unsigned_release_subjects(self):
        root = Path(__file__).resolve().parents[1]
        policy = a.load((root / a.RECORD).read_bytes())
        with tempfile.TemporaryDirectory() as temp:
            for name in ('release.zip', 'dist-manifest.json'):
                with self.subTest(subject=name):
                    file = Path(temp) / name
                    file.write_bytes(b'fixture')
                    with patch.object(a, 'api', return_value=None), self.assertRaisesRegex(ValueError, 'missing'):
                        a.attest(file, a.REPOS['pudl'], 'v0.112.1', 'a' * 40, policy['pudlAttestationRequired'])

    def test_attestation_present_invalid_before_latch_refuses(self):
        def invalid(): raise ValueError('invalid signature')
        with self.assertRaisesRegex(ValueError, 'invalid signature'):
            a.attestation(False, True, invalid)

    def test_attestation_missing_after_latch_refuses(self):
        with self.assertRaisesRegex(ValueError, 'missing'):
            a.attestation(True, False, lambda: self.fail('Verifier called without attestation'))

    def test_attestation_missing_before_latch_is_reported(self):
        self.assertEqual(a.attestation(False, False, lambda: self.fail('Unexpected verification')), 'not published')

    def test_valid_attestation_is_verified_before_latch(self):
        calls=[]
        self.assertEqual(a.attestation(False, True, lambda: calls.append(True)), 'verified')
        self.assertEqual(calls,[True])

    def test_pudl_verification_binds_the_published_signer(self):
        with tempfile.TemporaryDirectory() as temp:
            file=Path(temp)/'asset';file.write_bytes(b'fixture');calls=[]
            with patch.object(a,'api',return_value={'attestations':[{}]}),patch.object(a,'run',side_effect=lambda args:calls.append(args)):
                self.assertEqual(a.attest(file,a.REPOS['pudl'],'v0.112.1','a'*40,False),'verified')
            args=calls[0]
            self.assertEqual(args[args.index('--signer-workflow')+1],'paulmooreparks/pudl/.github/workflows/release-attest.yml')
            self.assertEqual(args[args.index('--source-ref')+1],'refs/heads/main')
            self.assertEqual(args[args.index('--source-digest')+1],'a'*40)
            self.assertIn('--deny-self-hosted-runners',args)

    def test_invalid_attestation_after_latch_refuses(self):
        with self.assertRaises(ValueError):
            a.attestation(True, True, lambda: a.need(False,'invalid'))

    def test_api_failure_cannot_become_missing(self):
        result=subprocess.CompletedProcess([],1,b'HTTP/2.0 403 Forbidden\n\n{}',b'')
        with patch.object(a.subprocess,'run',return_value=result), self.assertRaisesRegex(ValueError,'403'):
            a.api('fixture',missing=True)

    def test_malformed_attestation_response_cannot_mean_absent(self):
        with tempfile.TemporaryDirectory() as temp:
            file=Path(temp)/'asset';file.write_bytes(b'fixture')
            with patch.object(a,'api',return_value={}), self.assertRaisesRegex(ValueError,'Malformed'):
                a.attest(file,a.REPOS['pudl'],'v0.112.1','a'*40,False)

    def test_duplicate_json_refused(self):
        with self.assertRaises(ValueError): a.load(b'{"version":1,"version":2}')

    def test_nonportable_paths_refused(self):
        for name in ('../escape','/root','a\\b','a:b','a//b','a/CON.txt','x.','x '):
            with self.subTest(name=name), self.assertRaises(ValueError): a.safe(name)

    def test_aliases_and_invalid_metadata_refused(self):
        row={'path':'A','bytes':1,'sha256':'0'*64}
        with self.assertRaises(ValueError): a.inventory([row,dict(row,path='a')])
        with self.assertRaises(ValueError): a.inventory([dict(row,bytes=True)])

    def test_pin_allows_patch_and_refuses_minor(self):
        a.pin('0.112.2','0.112.0')
        with self.assertRaises(ValueError): a.pin('0.113.0','0.112.0')

    def test_digest_matches_vendored_manifest(self):
        root=Path(__file__).resolve().parents[1]
        manifest=a.load((root/(a.FRONT+'yavc/manifest.json')).read_bytes())
        self.assertEqual(a.aggregate(manifest['files']),manifest['digest'])

    def test_zip_verification_rejects_corruption_extras_missing_and_links(self):
        content=b'fixture'
        row={'path':'entry.txt','bytes':len(content),'sha256':a.sha(content)}
        cases=[('wrong bytes',[('entry.txt',b'wrong')]),('extra',[('entry.txt',content),('extra',b'')]),('missing',[]),('traversal',[('../escape',b'')])]
        for label, entries in cases:
            with self.subTest(label=label), tempfile.TemporaryDirectory() as temp:
                base=Path(temp); file=base/'archive.zip'
                with zipfile.ZipFile(file,'w') as z:
                    for name,data in entries: z.writestr(name,data)
                with self.assertRaises(ValueError): a.unpack(file,{'entry.txt':row},base/'out')
        with tempfile.TemporaryDirectory() as temp:
            base=Path(temp); file=base/'archive.zip'; info=zipfile.ZipInfo('entry.txt');info.create_system=3;info.external_attr=(0o120777<<16)
            with zipfile.ZipFile(file,'w') as z: z.writestr(info,content)
            with self.assertRaisesRegex(ValueError,'link'): a.unpack(file,{'entry.txt':row},base/'out')

    def test_zip_positive_and_sha384_negative(self):
        import base64,hashlib
        with tempfile.TemporaryDirectory() as temp:
            base=Path(temp); file=base/'archive.zip';data=b'payload'
            row={'path':'entry','bytes':len(data),'sha256':a.sha(data),'integrity':'sha384-'+base64.b64encode(hashlib.sha384(data).digest()).decode()}
            with zipfile.ZipFile(file,'w') as z:z.writestr('release/dist/entry',data)
            a.unpack(file,{'entry':row},base/'out',prefix='release/dist/',sri=True)
            self.assertEqual((base/'out/entry').read_bytes(),data)
            with self.assertRaisesRegex(ValueError,'384'):a.unpack(file,{'entry':dict(row,integrity='wrong')},base/'other',prefix='release/dist/',sri=True)

    def test_checksums_refuse_wrong_or_extra(self):
        with tempfile.TemporaryDirectory() as temp:
            file=Path(temp)/'checksums';file.write_text('0'*64+'  one.zip\n')
            a.sums(file,{'one.zip':'0'*64})
            with self.assertRaises(ValueError):a.sums(file,{'one.zip':'1'*64})

    def test_output_allowlist(self):
        self.assertTrue(a.allowed(a.RECORD))
        for name in ('go.mod','cmd/dinah-desktop/frontend/index.html','docs/design/other.md','scripts/adopt-upstream.ps1'):
            self.assertFalse(a.allowed(name))

    def test_verified_pudl_preparation_latches_policy(self):
        import base64,hashlib
        with tempfile.TemporaryDirectory() as temp:
            base=Path(temp);root=base/'root';scratch=base/'scratch';scratch.mkdir();vendor=root/(a.FRONT+'pudl');vendor.mkdir(parents=True)
            data=b'payload';(vendor/'entry').write_bytes(data);(vendor/'VERSION').write_text('0.112.0\n')
            commit='a'*40
            manifest={'version':'0.112.1','tag':'v0.112.1','commit':commit,'files':[{'path':'dist/entry','bytes':len(data),'sha256':a.sha(data),'integrity':'sha384-'+base64.b64encode(hashlib.sha384(data).digest()).decode()}]}
            mf=base/'pudl-0.112.1-dist-manifest.json';mf.write_text(json.dumps(manifest))
            archive=base/'pudl-0.112.1.zip'
            with zipfile.ZipFile(archive,'w') as z:z.writestr('pudl-0.112.1/dist/entry',data)
            checksum=base/'pudl-0.112.1.zip.sha256';checksum.write_text(a.hash_file(archive)+'  '+archive.name+'\n')
            assets={f.name:f for f in (mf,archive,checksum)}
            records={'pudlAttestationRequired':False,'yavc':{'pudlVersion':'0.112.0'}}
            with patch.object(a,'release',return_value={}),patch.object(a,'tag_commit',return_value=commit),patch.object(a,'asset',side_effect=lambda meta,name,folder:assets[name]),patch.object(a,'attest',return_value='verified'):
                a.prepare('pudl','0.112.1',root,scratch,records)
            self.assertTrue(records['pudlAttestationRequired'])
            self.assertEqual((vendor/'VERSION').read_text(),'0.112.0\n')

    def test_unexpected_output_refused_before_any_write(self):
        with tempfile.TemporaryDirectory() as temp:
            root=Path(temp)/'root';root.mkdir();(root/'go.mod').write_text('original')
            with self.assertRaises(ValueError):a.apply_update(root,Path(temp)/'stage',['go.mod'])
            self.assertEqual((root/'go.mod').read_text(),'original')

    def test_preflight_refuses_branch_divergence_and_dirty_tree(self):
        with tempfile.TemporaryDirectory() as temp:
            root=Path(temp).resolve()
            def g(*args):return subprocess.run(['git','-C',str(root),*args],check=True,capture_output=True)
            g('init','-b','master');g('config','user.email','fixture@example.invalid');g('config','user.name','Fixture')
            (root/'go.mod').write_text('module studio\n')
            for folder in (a.FRONT+'pudl','internal/web/static/pudl',a.FRONT+'yavc'):(root/folder).mkdir(parents=True)
            g('add','go.mod');g('commit','-m','Fixture');head=g('rev-parse','HEAD').stdout.decode().strip();g('update-ref','refs/remotes/origin/master',head)
            self.assertEqual(a.preflight(root),head)
            g('commit','--allow-empty','-m','Diverged fixture')
            with self.assertRaisesRegex(ValueError,'equal origin/master'):a.preflight(root)
            g('update-ref','refs/remotes/origin/master',g('rev-parse','HEAD').stdout.decode().strip())
            g('checkout','-b','other')
            with self.assertRaisesRegex(ValueError,'requires master'):a.preflight(root)
            g('checkout','master');(root/'go.mod').write_text('changed')
            with self.assertRaisesRegex(ValueError,'clean'):a.preflight(root)

class Combined(unittest.TestCase):
    def fixture(self, base, mismatch=False):
        import base64, hashlib
        root = base / 'root'; root.mkdir()
        assets = base / 'assets'; assets.mkdir()
        def put(name, data):
            file = root / name; file.parent.mkdir(parents=True, exist_ok=True)
            file.write_bytes(data if isinstance(data, bytes) else data.encode())
        old_digest = '0' * 64
        records = {'schema': 1, 'pudlAttestationRequired': True,
                   'pudl': {'version': '0.112.0'},
                   'yavc': {'version': '0.2.126', 'pudlVersion': '0.112.0', 'digest': old_digest}}
        put('.gitattributes', '* text=auto eol=lf\n/cmd/dinah-desktop/frontend/pudl/** -text\n/internal/web/static/pudl/** -text\n/cmd/dinah-desktop/frontend/yavc/** -text\n')
        put('go.mod', 'module studio\n')
        put(a.RECORD, json.dumps(records))
        for folder in (a.FRONT + 'pudl/', 'internal/web/static/pudl/'):
            put(folder + 'VERSION', '0.112.0\n'); put(folder + 'pudl.css', 'old')
        put(a.FRONT + 'yavc/manifest.json', json.dumps({'digest': old_digest}))
        put(a.DIGEST_TEST, 'const yavcReleaseDigest = "' + old_digest + '"\n')
        put(a.FRONT + 'PUDL.md', '# Library\n')
        put(a.FRONT + 'YAVC.md', '# Applets\n' + '\n'.join('| ' + k + ' | ' + v + ' |' for k, v in
            [('PUDL', '0.112.0'), ('Release', 'old'), ('Manifest digest', 'old'), ('Applets', 'old')]) + '\n')
        put(a.CONTENT, '# Content\n')
        for name in a.NOTICES: put(name, 'old notices\n')
        def init(folder):
            folder.mkdir(exist_ok=True)
            for args in [('init', '-b', 'master'), ('config', 'user.email', 'fixture@example.invalid'), ('config', 'user.name', 'Fixture')]:
                a.git(folder, *args)
            (folder / 'fixture.txt').write_text('fixture')
            a.git(folder, 'add', '.'); a.git(folder, 'commit', '-m', 'Fixture')
        init(root); init(base / 'dinah-extension-go')
        head = a.git(root, 'rev-parse', 'HEAD'); a.git(root, 'update-ref', 'refs/remotes/origin/master', head)
        data = b'verified distribution'
        pudl_files = {'pudl.css': data, 'pudl-windows.js': b'window fixture'}
        rows = [{'path': 'dist/' + n, 'bytes': len(d), 'sha256': a.sha(d),
                 'integrity': 'sha384-' + base64.b64encode(hashlib.sha384(d).digest()).decode()} for n, d in pudl_files.items()]
        (assets / 'pudl-0.113.0-dist-manifest.json').write_text(json.dumps({'version': '0.113.0', 'tag': 'v0.113.0', 'commit': 'a' * 40, 'files': rows}))
        archive = assets / 'pudl-0.113.0.zip'
        with zipfile.ZipFile(archive, 'w') as z:
            for n, d in pudl_files.items(): z.writestr('pudl-0.113.0/dist/' + n, d)
        (assets / (archive.name + '.sha256')).write_text(a.hash_file(archive) + '  ' + archive.name + '\n')
        bundled = {'pudl/' + n: d for n, d in pudl_files.items()}
        if mismatch: bundled['pudl/pudl.css'] = b'different validly manifested distribution'
        for name in ('editor', 'docs', 'diagrams', 'slides'):
            bundled['content/' + name + '/applet.json'] = json.dumps({'version': '1.0.0'}).encode()
        bundled['LICENSE'] = b'fixture license'
        files = [{'path': n, 'bytes': len(d), 'sha256': a.sha(d)} for n, d in bundled.items()]
        digest = a.aggregate(files)
        manifest = {'kind': 'portable-content-release-set', 'version': 1, 'profile': 'full', 'files': files, 'digest': digest}
        mf = assets / 'yavc-content-v0.2.999.manifest.json'; mf.write_text(json.dumps(manifest))
        archive = assets / 'yavc-content-v0.2.999.zip'
        with zipfile.ZipFile(archive, 'w') as z:
            for n, d in bundled.items(): z.writestr(n, d)
            z.writestr('manifest.json', mf.read_bytes())
        (assets / 'yavc-content-v0.2.999.sha256').write_text(a.hash_file(archive) + '  ' + archive.name + '\n' + a.hash_file(mf) + '  ' + mf.name + '\n')
        record = {'schema': 1, 'version': 'v0.2.999', 'commit': 'b' * 40, 'pudl': {'version': '0.113.0'}, 'packages': {'full': {
            'fileName': archive.name, 'manifestFileName': mf.name, 'sha256': a.hash_file(archive), 'manifestSha256': a.hash_file(mf),
            'size': archive.stat().st_size, 'contentDigest': digest, 'fileCount': len(files)}}}
        rf = assets / 'yavc-release-v0.2.999.json'; rf.write_text(json.dumps(record))
        (assets / (rf.name + '.sha256')).write_text(a.hash_file(rf) + '  ' + rf.name + '\n')
        return root, assets, head

    def perform(self, root, assets, dry=False, missing=None):
        import shutil
        original = a.run
        verified = []
        def command(args, cwd=None, env=None):
            if args[:2] == ['gh', '--version']: return b'gh version 2.104.0\n'
            if args[:3] == ['gh', 'attestation', 'verify']:
                verified.append(Path(args[3]).name); return b'verified'
            if args[:3] == ['go', 'run', './tools/notices']:
                for name in a.NOTICES: (cwd / name).write_text('new notices\n')
                return b''
            return original(args, cwd, env)
        def asset(meta, name, folder):
            dest = folder / name; shutil.copyfile(assets / name, dest); return dest
        missing_hash = a.hash_file(assets / missing) if missing else None
        def api(endpoint, missing=False):
            return None if endpoint.endswith('sha256:' + str(missing_hash)) else {'attestations': [{}]}
        with patch.object(a, 'run', side_effect=command), patch.object(a, 'asset', side_effect=asset), \
             patch.object(a, 'release', side_effect=lambda repo, tag: {'url': 'https://example.invalid/' + repo + '/' + tag}), \
             patch.object(a, 'tag_commit', side_effect=lambda repo, tag: ('a' if repo == a.REPOS['pudl'] else 'b') * 40), \
             patch.object(a, 'api', side_effect=api):
            receipt = a.adopt(root, 'pudl+yavc', '0.113.0', '0.2.999', dry)
        return receipt, verified

    def snapshot(self, root):
        return {p.relative_to(root).as_posix(): p.read_bytes() for p in root.rglob('*') if p.is_file() and '.git' not in p.relative_to(root).parts}

    def test_matching_pair_writes_both_in_one_commit_and_receipt(self):
        with tempfile.TemporaryDirectory() as tmp:
            root, assets, head = self.fixture(Path(tmp))
            receipt, verified = self.perform(root, assets)
            self.assertEqual(a.git(root, 'rev-list', '--count', head + '..HEAD'), '1')
            self.assertEqual(receipt['commit'], a.git(root, 'rev-parse', 'HEAD'))
            self.assertEqual(receipt['library'], 'pudl+yavc')
            self.assertEqual(receipt['attestation'], {'pudl': 'verified', 'yavc': 'verified'})
            self.assertEqual(len(verified), 4)
            self.assertEqual((root / (a.FRONT + 'pudl/VERSION')).read_text().strip(), '0.113.0')
            self.assertEqual(a.read_records(root)['yavc']['pudlVersion'], '0.113.0')
            self.assertEqual((root / (a.FRONT + 'pudl/pudl.css')).read_bytes(), (root / 'internal/web/static/pudl/pudl.css').read_bytes())
            self.assertTrue(all(a.allowed(name) for name in receipt['files']))
            self.assertEqual(a.git(root, 'status', '--porcelain'), '')

    def test_combined_mismatched_bytes_refuses_without_writes(self):
        with tempfile.TemporaryDirectory() as tmp:
            root, assets, head = self.fixture(Path(tmp), mismatch=True); before = self.snapshot(root)
            with self.assertRaisesRegex(ValueError, 'identical distribution bytes'): self.perform(root, assets)
            self.assertEqual(self.snapshot(root), before)
            self.assertEqual(a.git(root, 'rev-parse', 'HEAD'), head)
            self.assertEqual(a.git(root, 'status', '--porcelain'), '')

    def test_missing_attestation_on_either_release_refuses_without_writes(self):
        for subject in ('pudl-0.113.0.zip', 'pudl-0.113.0-dist-manifest.json', 'yavc-content-v0.2.999.zip', 'yavc-release-v0.2.999.json'):
            with self.subTest(subject=subject), tempfile.TemporaryDirectory() as tmp:
                root, assets, head = self.fixture(Path(tmp)); before = self.snapshot(root)
                with self.assertRaisesRegex(ValueError, 'attestation is missing'): self.perform(root, assets, missing=subject)
                self.assertEqual(self.snapshot(root), before)
                self.assertEqual(a.git(root, 'rev-parse', 'HEAD'), head)
                self.assertEqual(a.git(root, 'status', '--porcelain'), '')

    def test_combined_dry_run_checks_every_subject_and_writes_nothing(self):
        with tempfile.TemporaryDirectory() as tmp:
            root, assets, head = self.fixture(Path(tmp)); before = self.snapshot(root)
            receipt, verified = self.perform(root, assets, dry=True)
            self.assertIsNone(receipt['commit'])
            self.assertEqual(len(verified), 4)
            self.assertTrue(receipt['files'])
            self.assertEqual(self.snapshot(root), before)
            self.assertEqual(a.git(root, 'rev-parse', 'HEAD'), head)
            self.assertEqual(a.git(root, 'status', '--porcelain'), '')

    def test_combined_version_argument_is_required_only_for_pair(self):
        for library, peer in [('pudl+yavc', None), ('pudl', '0.2.999'), ('yavc', '0.2.999')]:
            with self.subTest(library=library), self.assertRaisesRegex(ValueError, 'YavcVersion'):
                a.adopt(Path('.'), library, '0.113.0', peer)


if __name__=='__main__':unittest.main()
