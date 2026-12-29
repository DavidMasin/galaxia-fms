// app.json, with what a build needs to tell a locked phone of notices. Each of the two ways takes something from Apple
// first, and without it a build with that way fails. So extra.push in app.json says which are in, and both are off:
//   apple: push through Apple. Expo switches it on for the app's id with the next build.
//   local: the part of the app that listens on the field's Wi-Fi. Apple has to approve it for the account.
// GALAXIA_PUSH=apple,local puts them in for one try, as in .github/workflows/test.yml. docs/notices.md has the rest.

module.exports = ({ config }) => {
  const asked = process.env.GALAXIA_PUSH?.split(',');
  const push = asked ? { apple: asked.includes('apple'), local: asked.includes('local') } : config.extra.push;
  const plugins = config.plugins.map((plugin) => (plugin[0] === 'expo-notifications' && push.apple
    ? ['expo-notifications', { enableRemoteNotifications: true, mode: 'production' }] : plugin));
  if (push.local) {
    plugins.push('./plugins/with-local-push');
  }
  return { ...config, plugins, extra: { ...config.extra, push } };
};
