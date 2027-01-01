import os
from pathlib import Path
import subprocess
import tempfile
import unittest


class TestCLI(unittest.TestCase):
    def setUp(self):
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        self.root = Path(temp.name).resolve()
        self.src = self.root / 'source'
        self.src.mkdir()
        (self.root / 'awtc').symlink_to(Path(__file__).resolve().with_name('awtc'))
        self.env = dict(PATH=str(self.root) + os.pathsep + os.environ['PATH'],
                        HOME=str(self.root), GIT_CONFIG_GLOBAL=os.devnull,
                        GIT_CONFIG_NOSYSTEM='1', GRADLE_USER_HOME=str(self.root / 'home'))
        self.git('init', '-q')
        wrapper = self.src / 'gradlew'
        wrapper.write_text('#!/bin/sh\nprintf "%s\\n" "$@" > "$HOME/called"\n')
        wrapper.chmod(0o755)
        (self.src / '.gitignore').write_text('.gradle/\nbuild/\n')
        self.commit()
        for name in ('.gradle', 'build'):
            directory = self.src / name
            directory.mkdir()
            (directory / 'cache.lock').write_text('untouched')

    def git(self, *args, cwd=None):
        return subprocess.check_output(['git', *args], cwd=cwd or self.src, env=self.env)

    def commit(self):
        self.git('add', '.')
        self.git('-c', 'user.name=test', '-c', 'user.email=test@example.invalid',
                 'commit', '-qm', 'fixture')

    def cli(self, name, *args, trust=True, ok=False, source=None):
        cmd = ['awtc', source or self.src, name]
        if trust:
            cmd.append('--trust-source')
        result = subprocess.run([*cmd, *args], cwd=self.root, env=self.env,
                                capture_output=True, text=True)
        self.assertEqual(result.returncode, 0 if ok else 2, result.stderr)
        return result.stdout

    def test_guards(self):
        self.cli('new', trust=False)
        self.cli('new', '--trust', trust=False)
        for args in [('--task',), ('--task=',), ('--task=--scan',),
                     ('--task', 'help --scan'), ('--task', ':app::test'),
                     ('--off',), ('--offline=false',), ('--unknown',)]:
            with self.subTest(args=args):
                self.cli('new', *args)
        (self.root / 'broken').symlink_to('missing')
        (self.root / 'alias').symlink_to(self.src)
        for name in ['', '.', '..', '../outside', 'a/b', 'broken', 'source']:
            self.cli(name)
        self.cli('new', source=self.root / 'alias')
        self.cli('new', source=self.src / 'build')
        self.env['GIT_DIR'] = str(self.src / '.git')
        self.cli('new')
        del self.env['GIT_DIR']
        (self.src / 'extra').touch()
        self.cli('new')
        self.commit()
        (self.src / 'gradlew').write_text('dirty')
        self.cli('new', '--dry-run')
        self.cli('new')
        self.assertFalse((self.root / 'new').exists())

    def test_wrapper(self):
        wrapper = self.src / 'gradlew'

        def rejected():
            self.assertEqual(self.git('status', '--porcelain'), b'')
            self.cli('new')
            self.cli('new', '--dry-run')
            self.assertFalse((self.root / 'new').exists())

        wrapper.rename(self.src / 'script')
        self.commit()
        rejected()
        wrapper.symlink_to('script')
        self.commit()
        rejected()
        wrapper.unlink()
        wrapper.write_text('#!/bin/sh\n')
        wrapper.chmod(0o644)
        self.commit()
        rejected()
        self.git('config', 'core.filemode', 'false')
        wrapper.chmod(0o755)
        rejected()  # Executable locally, but not in HEAD.
        self.git('update-index', '--chmod=+x', 'gradlew')
        self.commit()
        wrapper.chmod(0o644)
        rejected()  # Executable in HEAD, but not locally.

    def test_tracked_cache_link(self):
        module = self.src / 'module'
        module.mkdir()
        (module / '.gradle').symlink_to('../.gradle')
        self.commit()
        self.cli('new')
        self.assertFalse((self.root / 'new').exists())

    def test_worktree(self):
        name = "team's $(touch injected)"
        dst = self.root / name
        before = self.git('worktree', 'list', '--porcelain')
        plan = self.cli(name, '--dry-run', ok=True)
        self.assertTrue(plan.rstrip().endswith('&& ./gradlew --build-cache help'))
        self.assertFalse(dst.exists())
        self.assertEqual(before, self.git('worktree', 'list', '--porcelain'))
        output = self.cli(name, '--task', ':app:assembleDebug', '--offline', ok=True)
        self.assertEqual(self.git('rev-parse', 'HEAD', cwd=dst), self.git('rev-parse', 'HEAD'))
        self.assertEqual(self.git('branch', '--show-current', cwd=dst), b'')
        for path in ['.gradle', 'build']:
            self.assertFalse(os.path.lexists(dst / path))
            self.assertEqual((self.src / path / 'cache.lock').read_text(), 'untouched')
        marker = self.root / 'called'
        self.assertFalse(marker.exists())
        subprocess.run(['sh', '-c', output.splitlines()[-1]], check=True,
                       cwd=self.root, env=self.env)
        self.assertEqual(marker.read_text().splitlines(),
                         ['--build-cache', '--offline', ':app:assembleDebug'])
        self.assertFalse((self.root / 'injected').exists())
        self.cli(name)
        self.git('-C', '../' + name, 'switch', '-q', '-c', 'feature')
        self.assertEqual(self.git('branch', '--show-current', cwd=dst), b'feature\n')


if __name__ == '__main__':
    unittest.main()
