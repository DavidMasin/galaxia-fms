// The words of the notices, in the app and on the phone's lock screen.

export const alertWords = {
  title: 'Notices',
  new: 'New',
  isNew: (count: number) => `${count} new`,
  none: 'Nothing to tell. What needs somebody at the field shows up here, and stays for the evening.',
  overSince: (time: string) => `over since ${time}`,
  times: (count: number) => `${count} times`,
  tooOld: 'This field\'s Galaxia is older and keeps no notices.',
  phone: {
    title: 'Notices on this phone',
    on: 'On',
    off: 'Off',
    turnOn: 'Tell me on this phone',
    turnOff: 'Stop telling me on this phone',
    open: 'While Galaxia is open, it tells you at once, on whichever of its screens you are. This needs no switch.',
    // What the phone's own system does with an app that is not on the screen, as it is.
    closed: {
      ios: 'While Galaxia is closed or the phone is locked, do not count on it. iOS seldom lets an app look by itself: '
        + 'often hours apart, and never while the phone is locked. The number on Galaxia\'s icon is from the last look.',
      android: 'While Galaxia is closed, it can look only about every 15 minutes, and later while the phone saves power.',
      web: 'A browser cannot do this. It works in the app on a phone.',
    },
    needsWifi: 'It asks the field\'s own computer over the field\'s Wi-Fi. Nothing goes through Apple, Google or the internet.',
    refused: 'The phone does not allow Galaxia to show notifications. You can allow it in the phone\'s settings.',
    settings: 'Open the settings',
    failed: 'This could not be switched on. Try again.',
    notStop: 'A notice only tells you something. It stops no robot, and none coming does not mean that all is well.',
  },
  // On the lock screen anybody can read it, so these say neither who nor which computer.
  lock: {
    computer: 'A computer asks to be let in',
    robot: 'Something is wrong with the robot',
    battery: 'The robot\'s battery is low',
    code: 'The robot\'s program says something is wrong',
    device: 'A field device needs somebody',
    access: 'Somebody\'s access ends soon',
    disk: 'The field\'s computer needs somebody',
    field_app: 'The field\'s computer needs somebody',
    other: 'Something at the field needs somebody',
  } as Record<string, string>,
  lockText: (time: string) => `Since ${time}. Open Galaxia to see how it is now.`,
};
