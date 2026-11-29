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

if __name__=='__main__':unittest.main()
