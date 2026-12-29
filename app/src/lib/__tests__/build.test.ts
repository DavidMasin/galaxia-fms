import { readFileSync } from 'fs';
import path from 'path';

interface Config { plugins: (string | [string, Record<string, unknown>])[]; extra: { push: { apple: boolean; local: boolean } } }

const folder = path.join(__dirname, '../../..');

function build(push?: string): Config {
  if (push === undefined) {
    delete process.env.GALAXIA_PUSH;
  } else {
    process.env.GALAXIA_PUSH = push;
  }
  const { expo } = JSON.parse(readFileSync(path.join(folder, 'app.json'), 'utf8')) as { expo: Config };
  return (require(path.join(folder, 'app.config.js')) as (from: { config: Config }) => Config)({ config: expo });
}

const has = (config: Config, plugin: string) => config.plugins.some((one) => one === plugin);
const notifications = (config: Config) => config.plugins.find((one) => one[0] === 'expo-notifications')?.[1];

// Apple refuses a build that has one of them before it was allowed, so nobody gets one by accident.
test('a build has neither way to a locked phone unless app.json says so', () => {
  const config = build();
  expect(config.extra.push).toEqual({ apple: false, local: false });
  expect(notifications(config)).toEqual({ enableRemoteNotifications: false });
  expect(has(config, './plugins/with-local-push')).toBe(false);
});

test('each way can be put in by itself', () => {
  expect(notifications(build('apple'))).toMatchObject({ enableRemoteNotifications: true, mode: 'production' });
  expect(has(build('apple'), './plugins/with-local-push')).toBe(false);
  expect(has(build('local'), './plugins/with-local-push')).toBe(true);
  expect(notifications(build('local'))).toEqual({ enableRemoteNotifications: false });
  build();
});
