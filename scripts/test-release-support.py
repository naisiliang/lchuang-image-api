import importlib.util
import pathlib
import tempfile
import unittest

spec = importlib.util.spec_from_file_location('release_support', pathlib.Path(__file__).with_name('release_support.py'))
r = importlib.util.module_from_spec(spec); spec.loader.exec_module(r)

class ReleaseStaging(unittest.TestCase):
    def setUp(self):
        self.temp = tempfile.TemporaryDirectory(); self.addCleanup(self.temp.cleanup)
        self.root = pathlib.Path(self.temp.name)/'root'; self.stage = pathlib.Path(self.temp.name)/'stage'
        for p in ['skill/lchuang-image-api/'+x for x in r.SKILL_FILES] + list(r.DOC_FILES) + ['scripts/install.sh','scripts/rollback.sh','scripts/install.cmd','scripts/install.ps1','scripts/rollback.ps1']:
            f = self.root/p; f.parent.mkdir(parents=True,exist_ok=True); f.write_text('public fixture')
    def test_private_files_excluded(self):
        for p in ['auth.json','config.local.json','config-paths.json','registry/user-models.json','notes/private.txt','my-token.txt','outputs/image.png']:
            f=self.root/'skill/lchuang-image-api'/p; f.parent.mkdir(parents=True,exist_ok=True);f.write_text('private fixture')
        for target_os, installers in [('linux', {'install.sh','rollback.sh'}), ('windows', {'install.cmd','install.ps1','rollback.ps1'})]:
            stage=self.stage/target_os
            r.stage_public(self.root,stage,target_os)
            names=[p.relative_to(stage).as_posix() for p in stage.rglob('*') if p.is_file()]
            self.assertEqual(set(names), {'lchuang-image-api/'+p for p in r.SKILL_FILES}|set(r.DOC_FILES)|installers)
            r.check_member_names(stage,names)
            with self.assertRaises(RuntimeError): r.check_member_names(stage,names+['auth.json'])
            with self.assertRaises(RuntimeError): r.check_member_names(stage,names+[names[0]])
    def test_missing_public_fails_closed(self):
        (self.root/'skill/lchuang-image-api/SKILL.md').unlink()
        with self.assertRaises(RuntimeError): r.stage_public(self.root,self.stage,'windows')
    def test_symlink_rejected(self):
        p=self.root/'skill/lchuang-image-api/SKILL.md';p.unlink()
        try:p.symlink_to(self.root/'README.md')
        except (OSError,NotImplementedError):self.skipTest('symlink privilege unavailable')
        with self.assertRaises(RuntimeError):r.stage_public(self.root,self.stage,'linux')
    def test_symlink_directory_rejected(self):
        p=self.root/'skill/lchuang-image-api/agents';p.rename(p.with_name('other'))
        try:p.symlink_to(p.with_name('other'),target_is_directory=True)
        except (OSError,NotImplementedError):self.skipTest('symlink privilege unavailable')
        with self.assertRaises(RuntimeError):r.stage_public(self.root,self.stage,'linux')

class ReleasePolicy(unittest.TestCase):
    def setUp(self):
        import release_policy as p
        self.p = p
        self.sha = 'a' * 40
        self.record = {
            'release_tag': 'v3.0.0', 'candidate_tag': 'v3.0.0-rc.4',
            'candidate_commit': self.sha, 'maintainer_approved': True,
            'live_matrix_pass': True, 'unsigned_platforms_accepted': True,
            'configuration_reviewed': True,
            'stable_platforms': ['windows-amd64','linux-amd64','darwin-amd64'],
            'experimental_platforms': ['windows-arm64'],
            'evidence': 'synthetic approval fixture',
        }

    def test_candidate_and_stable_ref_modes(self):
        p = self.p
        self.assertEqual(p.publication_mode('v3.0.0-rc.4','refs/heads/main'),'candidate')
        self.assertEqual(p.publication_mode('v3.0.0-rc.4','refs/tags/v3.0.0-rc.4'),'candidate')
        self.assertEqual(p.publication_mode('v3.0.0','refs/heads/main'),'skip')
        self.assertEqual(p.publication_mode('v3.0.0','refs/heads/review'),'skip')
        self.assertEqual(p.publication_mode('v3.0.0','refs/tags/v3.0.0'),'stable')
        for tag, ref in [('v3.0.0','refs/tags/v3.0.1'),('v3.0.0-dev','refs/heads/main')]:
            with self.assertRaises(ValueError): p.publication_mode(tag,ref)

    def test_stable_approval_required(self):
        p = self.p
        p.validate_approval('v3.0.0',self.record,self.sha,['README.md','skill/lchuang-image-api/VERSION'])
        for key in ('maintainer_approved','live_matrix_pass','unsigned_platforms_accepted','configuration_reviewed','evidence','stable_platforms','experimental_platforms'):
            bad = dict(self.record); bad.pop(key)
            with self.subTest(key=key), self.assertRaises(ValueError):
                p.validate_approval('v3.0.0',bad,self.sha,[])
        with self.assertRaises(ValueError):
            p.validate_approval('v3.0.0',self.record,'b'*40,[])
        for path in ('cmd/lchuang-image/jobs.go','go.mod','skill/lchuang-image-api/SKILL.md','scripts/install.ps1'):
            with self.subTest(path=path), self.assertRaises(ValueError):
                p.validate_approval('v3.0.0',self.record,self.sha,[path])

    def test_missing_approval_file(self):
        with tempfile.TemporaryDirectory() as root:
            with self.assertRaises(ValueError):
                self.p.check_stable(root,'v3.0.0')

if __name__=='__main__':unittest.main()
