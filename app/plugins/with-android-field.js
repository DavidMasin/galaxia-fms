// What the Android app needs beyond app.json. Nothing here touches the iPhone app.
const fs = require('node:fs');
const path = require('node:path');
const { AndroidConfig, withAndroidManifest, withAppBuildGradle, withDangerousMod, withGradleProperties, withStringsXml } =
  require('expo/config-plugins');

// How a release is signed: with the key that the build is given (docs/app-android.md), or else, to try it, with the one
// that comes with every React Native app.
const signing = `
    signingConfigs {
        if (System.getenv('GALAXIA_KEYSTORE')) {
            field {
                storeFile file(System.getenv('GALAXIA_KEYSTORE'))
                storePassword System.getenv('GALAXIA_KEYSTORE_PASSWORD')
                keyAlias System.getenv('GALAXIA_KEY_ALIAS')
                keyPassword System.getenv('GALAXIA_KEYSTORE_PASSWORD')
            }
            buildTypes.release.signingConfig signingConfigs.field
        }
    }
    if (System.getenv('GALAXIA_VERSION_CODE')) {
        defaultConfig.versionCode System.getenv('GALAXIA_VERSION_CODE').toInteger()
    }
`;
const signingAt = '\nandroid {\n';

// The camera's code reader is Google's and tells Google how it is used. These are the parts that do the telling.
const tellGoogle = [
  'com.google.android.datatransport.runtime.backends.TransportBackendDiscovery',
  'com.google.android.datatransport.runtime.scheduling.jobscheduling.JobInfoSchedulerService',
];

function withoutTelling(config) {
  return withAndroidManifest(config, (mod) => {
    const { manifest } = mod.modResults;
    manifest.$['xmlns:tools'] = 'http://schemas.android.com/tools';
    const application = AndroidConfig.Manifest.getMainApplicationOrThrow(mod.modResults);
    application.$['android:networkSecurityConfig'] = '@xml/network_security_config';
    application.service = (application.service ?? []).filter((each) => !tellGoogle.includes(each.$['android:name']));
    tellGoogle.forEach((name) => application.service.push({ $: { 'android:name': name, 'tools:node': 'remove' } }));
    return mod;
  });
}

// No authority counts in this app, neither Android's own nor one that a school put on the phone: the only certificate it
// ever takes is the field's own, which the module compares itself. Without this the FMS's pages would open, without a
// question to the module, on any computer whose certificate the phone happens to trust.
// Asking an address what is there goes over HTTP, as on iPhone. src/api/client.ts lets no password or token go that way.
const networkRules = `<?xml version="1.0" encoding="utf-8"?>
<network-security-config>
  <base-config cleartextTrafficPermitted="true">
    <trust-anchors />
  </base-config>
</network-security-config>
`;

function withNetworkRules(config) {
  return withDangerousMod(config, ['android', async (mod) => {
    const folder = path.join(mod.modRequest.platformProjectRoot, 'app/src/main/res/xml');
    await fs.promises.mkdir(folder, { recursive: true });
    await fs.promises.writeFile(path.join(folder, 'network_security_config.xml'), networkRules);
    return mod;
  }]);
}

function withSigning(config) {
  return withAppBuildGradle(config, (mod) => {
    const { contents } = mod.modResults;
    if (!contents.includes('GALAXIA_KEYSTORE')) {
      const block = contents.match(/\nandroid \{\n[\s\S]*?\n\}\n/)?.[0];
      if (!contents.includes(signingAt) || block === undefined) {
        throw new Error('build.gradle changed: with-android-field does not know where to put its lines');
      }
      // At the end of the block, after the release was given the other key.
      mod.modResults.contents = contents.replace(block, () => block.replace(/\n\}\n$/, () => `\n${signing}}\n`));
    }
    return mod;
  });
}

function withProperties(config) {
  return withGradleProperties(config, (mod) => {
    const set = (key, value) => {
      mod.modResults = mod.modResults.filter((each) => each.type !== 'property' || each.key !== key);
      mod.modResults.push({ type: 'property', key, value });
    };
    set('android.minSdkVersion', '26'); // What reads the field's certificate is in Android from 8 on.
    set('reactNativeArchitectures', 'armeabi-v7a,arm64-v8a'); // Those of phones. An emulator's is given to the build.
    return mod;
  });
}

// The name under the icon, as on iPhone.
function withShortName(config) {
  return withStringsXml(config, (mod) => {
    mod.modResults = AndroidConfig.Strings.setStringItem([{ $: { name: 'app_name' }, _: 'Galaxia' }], mod.modResults);
    return mod;
  });
}

module.exports = (config) => withShortName(withProperties(withSigning(withNetworkRules(withoutTelling(config)))));
