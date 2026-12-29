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
    turnOn: 'Tell me while this phone is locked',
    turnOff: 'Stop telling me while it is locked',
    open: 'While Galaxia is open, it tells you at once, on whichever of its screens you are. This needs no switch.',
    closed: 'While Galaxia is closed or the phone is locked, it tells you nothing. Keep it open to be told.',
    // This app could, and the field is not set up for it.
    fieldNot: 'This field is not set up to tell a locked phone. That is done on its computer: Setup, Notices on phones.',
    // Where the field and this app have a way to a locked phone. Networks are the names of the field's Wi-Fi.
    wifi: (networks: string) => `On the field's Wi-Fi (${networks}) this phone also hears it while it is locked or Galaxia is `
      + 'closed. It comes from the field\'s own computer, and nothing leaves the field.',
    apple: 'If the field\'s computer does not reach this phone itself, it asks Apple to show one line here: “Something at the '
      + 'field needs you”. Apple gets that line and this phone\'s push token, and nothing else. It needs the internet, at the field and here.',
    waysFailed: 'This phone could not be set up to hear it while it is locked. Open this screen again to try once more.',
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
