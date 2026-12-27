// iOS keeps what the app loads in a file, together with the headers of the request, and so with the token. This turns that
// off, and removes the file of a version of the app that still kept one.
const { withAppDelegate } = require('expo/config-plugins');

const before = '    let delegate = ReactNativeDelegate()\n';
const code = `    if let caches = FileManager.default.urls(for: .cachesDirectory, in: .userDomainMask).first {
      let folder = caches.appendingPathComponent(Bundle.main.bundleIdentifier ?? "")
      for name in ["Cache.db", "Cache.db-wal", "Cache.db-shm", "fsCachedData"] {
        try? FileManager.default.removeItem(at: folder.appendingPathComponent(name))
      }
    }
    URLCache.shared = URLCache(memoryCapacity: 0, diskCapacity: 0, directory: nil)
`;

module.exports = (config) => withAppDelegate(config, (mod) => {
  const { contents } = mod.modResults;
  if (!contents.includes(code)) {
    if (!contents.includes(before)) {
      throw new Error('AppDelegate.swift changed: with-no-url-cache does not know where to put its lines');
    }
    mod.modResults.contents = contents.replace(before, code + before);
  }
  return mod;
});
