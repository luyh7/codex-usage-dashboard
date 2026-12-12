// Keep runtime platform keys stable; use familiar OS names in downloads.
export const downloadPlatform = (key) => key.replace(/^darwin-/, 'macos-');
export const nativeAssetName = (version, key) =>
  `cousash-${version}-cli-${downloadPlatform(key)}${key.startsWith('windows-') ? '.exe' : ''}`;
export const desktopAssetName = (version, key) => {
  const suffix = key.startsWith('windows-') ? '-setup.exe' : key.startsWith('darwin-') ? '.dmg' : '.deb';
  return `cousash-${version}-${downloadPlatform(key)}${suffix}`;
};
