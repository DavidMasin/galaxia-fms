// Adds the part of the app that listens for notices on the field's Wi-Fi (local-push/): an extension of its own, with what
// Apple has to allow for it. Only in the app when extra.push.local in app.json says so (app.config.js).
const { withDangerousMod, withEntitlementsPlist, withInfoPlist, withXcodeProject } = require('expo/config-plugins');
const plist = require('@expo/plist').default;
const fs = require('fs');
const path = require('path');

const name = 'GalaxiaNotices';
const sources = [
  'local-push/NoticesProvider.swift', 'local-push/NoticesNews.swift',
  'modules/field-link/ios/PinnedLink.swift', 'modules/field-link/ios/AnswerReader.swift',
];
const allowed = { 'com.apple.developer.networking.networkextension': ['app-push-provider'] };

module.exports = (config) => {
  const app = config.ios.bundleIdentifier;
  const group = `$(AppIdentifierPrefix)${app}.notices`;
  const entitlements = { ...allowed, 'keychain-access-groups': [group] };
  // For Expo, which makes the extension's own signing profile before there is an Xcode project.
  config.extra = {
    ...config.extra,
    eas: {
      ...config.extra?.eas,
      build: { experimental: { ios: { appExtensions: [{ targetName: name, bundleIdentifier: `${app}.notices`, entitlements }] } } },
    },
  };

  config = withEntitlementsPlist(config, (mod) => {
    // The app's own group comes first: that is where all it kept so far is, the account's token too.
    Object.assign(mod.modResults, allowed, { 'keychain-access-groups': [`$(AppIdentifierPrefix)${app}`, group] });
    return mod;
  });
  config = withInfoPlist(config, (mod) => {
    mod.modResults.GalaxiaNoticesGroup = group;
    return mod;
  });

  config = withDangerousMod(config, ['ios', (mod) => {
    const { projectRoot, platformProjectRoot } = mod.modRequest;
    const folder = path.join(platformProjectRoot, name);
    fs.mkdirSync(folder, { recursive: true });
    for (const source of sources) {
      fs.copyFileSync(path.join(projectRoot, source), path.join(folder, path.basename(source)));
    }
    fs.writeFileSync(path.join(folder, `${name}.entitlements`), plist.build(entitlements));
    fs.writeFileSync(path.join(folder, `${name}-Info.plist`), plist.build({
      CFBundleDevelopmentRegion: 'en',
      CFBundleDisplayName: 'Galaxia notices',
      CFBundleExecutable: '$(EXECUTABLE_NAME)',
      CFBundleIdentifier: '$(PRODUCT_BUNDLE_IDENTIFIER)',
      CFBundleInfoDictionaryVersion: '6.0',
      CFBundleName: '$(PRODUCT_NAME)',
      CFBundlePackageType: 'XPC!',
      // Apple wants the same two as in the app. Expo's build writes its own number into both.
      CFBundleShortVersionString: mod.version,
      CFBundleVersion: mod.ios.buildNumber ?? '1',
      GalaxiaNoticesGroup: group,
      NSAppTransportSecurity: { NSAllowsArbitraryLoads: true },
      NSExtension: {
        NSExtensionPointIdentifier: 'com.apple.networkextension.app-push',
        NSExtensionPrincipalClass: '$(PRODUCT_MODULE_NAME).NoticesProvider',
      },
      NSLocalNetworkUsageDescription: mod.ios.infoPlist.NSLocalNetworkUsageDescription,
    }));
    return mod;
  }]);

  return withXcodeProject(config, (mod) => {
    const project = mod.modResults;
    if (project.pbxTargetByName(name)) {
      return mod;
    }
    // Without these two the app would not wait for the extension to be built.
    project.hash.project.objects.PBXTargetDependency ??= {};
    project.hash.project.objects.PBXContainerItemProxy ??= {};
    const files = sources.map((source) => path.basename(source));
    const group = project.addPbxGroup([...files, `${name}.entitlements`, `${name}-Info.plist`], name, name);
    project.addToPbxGroup(group.uuid, project.getFirstProject().firstProject.mainGroup);
    const target = project.addTarget(name, 'app_extension', name, `${app}.notices`);
    project.addBuildPhase(files, 'PBXSourcesBuildPhase', 'Sources', target.uuid);
    project.addBuildPhase([], 'PBXFrameworksBuildPhase', 'Frameworks', target.uuid);
    const list = project.pbxXCConfigurationList()[target.pbxNativeTarget.buildConfigurationList];
    for (const { value } of list.buildConfigurations) {
      Object.assign(project.pbxXCBuildConfigurationSection()[value].buildSettings, {
        APPLICATION_EXTENSION_API_ONLY: 'YES',
        CODE_SIGN_ENTITLEMENTS: `${name}/${name}.entitlements`,
        CODE_SIGN_STYLE: 'Automatic',
        IPHONEOS_DEPLOYMENT_TARGET: '16.4',
        SWIFT_VERSION: '5.0',
        TARGETED_DEVICE_FAMILY: '"1,2"',
      });
    }
    return mod;
  });
};
