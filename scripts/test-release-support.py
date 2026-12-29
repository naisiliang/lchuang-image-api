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
        for p in ['skill/lchuang-image-api/'+x for x in r.SKILL_FILES] + list(r.DOC_FILES) + ['scripts/install.sh','scripts/install.cmd','scripts/install.ps1','scripts/rollback.ps1']:
            f = self.root/p; f.parent.mkdir(parents=True,exist_ok=True); f.write_text('public fixture')
    def test_private_files_excluded(self):
        for p in ['auth.json','config.local.json','config-paths.json','registry/user-models.json','notes/private.txt','my-token.txt','outputs/image.png']:
            f=self.root/'skill/lchuang-image-api'/p; f.parent.mkdir(parents=True,exist_ok=True);f.write_text('private fixture')
        r.stage_public(self.root,self.stage,'linux')
        names=[p.relative_to(self.stage).as_posix() for p in self.stage.rglob('*') if p.is_file()]
        self.assertEqual(set(names), {'lchuang-image-api/'+p for p in r.SKILL_FILES}|set(r.DOC_FILES)|{'install.sh'})
        r.check_member_names(self.stage,names)
        with self.assertRaises(RuntimeError): r.check_member_names(self.stage,names+['auth.json'])
        with self.assertRaises(RuntimeError): r.check_member_names(self.stage,names+[names[0]])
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

if __name__=='__main__':unittest.main()
