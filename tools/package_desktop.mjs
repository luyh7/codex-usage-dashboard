// Wrap the same executable verified by package_release. Never package a second service.
import { execFileSync } from 'node:child_process';
import { chmod, copyFile, mkdir, mkdtemp, rm, symlink, writeFile } from 'node:fs/promises';
import path from 'node:path';

export async function packageDesktop(root, binary, version, dest) {
  const tmp = await mkdtemp(path.join(root, 'dist', 'desktop-'));
  const run = (tool, args) => execFileSync(tool, args, { cwd: root, stdio: 'inherit' });
  try {
    if (process.platform === 'darwin') {
      const app = path.join(tmp, 'Codex Usage Dashboard MyGo.app');
      run('go', ['run', './tools/macosbundle', '-o', app]);
      run('codesign', ['--verify', '--strict', app]);
      // Tauri strips the top-level .app directory during extraction.
      execFileSync(
        '/usr/bin/tar',
        ['-czf', dest.replace(/\.dmg$/, '.app.tar.gz'), '-C', tmp, path.basename(app)],
        {
          env: { ...process.env, COPYFILE_DISABLE: '1' },
        },
      );
      await symlink('/Applications', path.join(tmp, 'Applications'));
      run('hdiutil', [
        'create',
        '-ov',
        '-format',
        'UDZO',
        '-volname',
        'Codex Usage Dashboard',
        '-srcfolder',
        tmp,
        dest,
      ]);
      run('hdiutil', ['verify', dest]);
    } else if (process.platform === 'win32') {
      run('makensis', [
        '/V2',
        '/DBINARY=' + binary,
        '/DVERSION=' + version,
        '/DOUTPUT=' + dest,
        '/DICON=' + path.join(root, 'assets/icons/icon.ico'),
        path.join(root, 'tools/windows.nsi'),
      ]);
    } else {
      const put = async (name, content) => {
        const file = path.join(tmp, name);
        await mkdir(path.dirname(file), { recursive: true });
        if (typeof content === 'string') await writeFile(file, content);
        else await copyFile(content.from, file);
        return file;
      };
      await chmod(tmp, 0o755);
      const exe = await put('usr/bin/codex-usage-dashboard', { from: binary });
      await chmod(exe, 0o755);
      await put('usr/share/pixmaps/codex-usage-dashboard.png', {
        from: path.join(root, 'assets/icons/icon.png'),
      });
      await put(
        'usr/share/applications/codex-usage-dashboard.desktop',
        '[Desktop Entry]\nType=Application\nName=Codex Usage Dashboard\nExec=codex-usage-dashboard\nIcon=codex-usage-dashboard\nTerminal=false\nCategories=Development;\n',
      );
      await put(
        'DEBIAN/control',
        'Package: codex-usage-dashboard\nVersion: ' +
          version.replace('-dev', '~dev') +
          '\nArchitecture: amd64\nMaintainer: Codex Usage Dashboard <noreply@github.com>\nDescription: Local Codex session usage dashboard\n',
      );
      run('dpkg-deb', ['--root-owner-group', '--build', tmp, dest]);
      run('dpkg-deb', ['--info', dest]);
    }
  } finally {
    await rm(tmp, { recursive: true, force: true });
  }
}
