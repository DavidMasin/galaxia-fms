---
title: Build and test the app
description: For developers - run the Galaxia app from source, build the iPhone app with your own Apple and Expo accounts, and test it on simulators.
---

# Build and test the app

This page is for whoever changes the app, or builds it for a team. The app is in
[`app/`](https://github.com/Galaxia5987/galaxia-fms/tree/main/app) of the repository: one source for iPhone, iPad and Android, written with Expo and React Native.

## Run it on your computer

You need [Node.js](https://nodejs.org) 22 and, for a field to talk to, [Go](https://go.dev).

```
cd app
npm ci
npx expo start        # press w to open it in a browser
```

The browser is the quickest way to see a change. **Look around without a field** works there at once. In a browser the app has no
camera for the code, finds no field by itself, keeps nothing after a reload, and uses plain HTTP, so it checks no certificate.

To try it against a simulated field, start both programs from the root of the repository, each in its own window:

```
go run . -dev -no-window -port 8080
go run ./cmd/galaxia-field -simulate -no-window
```

The browser refuses a page of one address that asks another one, and the FMS refuses it too. So put a small proxy in front that
serves the app (`npx expo export -p web` writes it to `dist/`) and passes `/api` on to the FMS with the FMS's own address as `Origin`.

Before you commit:

```
npx tsc --noEmit && npx eslint . && npx jest
```

## How it is made

- `src/api` is the client and the messages, `src/store` the session, the live connection and the stop sheet, `src/lib` the rules without a
    screen, `src/components` what screens are made of, and `src/app` the screens by address.
- All words are in `src/strings.ts` and `src/strings/`, all colours in `src/theme/colors.ts`. Nothing names a game: the controls come from the
    game's definition.
- `src/lib/demo` is the demo field.
- `modules/field-link` makes the connections on a phone: a small native module that compares the field's certificate with the one from the code.
    [Everything the app can do](everything.md#what-is-kept-on-the-phone) says why it does not use the phone's usual way.
- What the FMS adds for the app is in [`web/api_app.go`](https://github.com/Galaxia5987/galaxia-fms/blob/main/web/api_app.go): the live connection
    `/api/v1/app/live`, `/api/v1/stop`, `/api/v1/match/{command}` and the team list. [openapi.yaml](../openapi.yaml) describes them.

## The iPhone app with your own accounts

[Get the app](get.md#iphone-and-ipad) says what you need and what it costs. Our own ids are in the source, and you cannot build or send anything with them.

1. In `app/app.json`, set `ios.bundleIdentifier` and `android.package` to a name of your own, such as `org.example.team1234.galaxia`. Take out `owner` and
    `extra.eas.projectId`: they are our Expo project.
1. In `app/eas.json`, under `submit.production.ios`, take out `ascAppId`, and give `appName` a name that no other app has, such as
    `Galaxia FMS 1234`.
1. Sign in to Expo and make your own project:

     ```
     cd app
     npm ci
     npx eas-cli login
     npx eas-cli init
     ```

     If it cannot write the project's id into the settings by itself, it prints the id. Put it into `app.json` as `extra.eas.projectId`.

1. Build it and send it to TestFlight:

     ```
     npx eas-cli build --platform ios --profile production --auto-submit
     ```

     The first time it asks for your Apple account and makes the certificates. Expo keeps them, not the repository. You should see a link to the
     build, and after it is done and Apple has looked it over, the build in TestFlight in App Store Connect.

1. Invite your people there.

The build number goes up by itself. Raise `version` in `app.json` for a new version. This sends to TestFlight only; nothing is released in the App
Store. [Expo's guide](https://docs.expo.dev/submit/ios/) has more about each step. What a build needs to
[tell a locked phone](notices.md#while-the-phone-is-locked) is switched off.

## Android

[The app on Android phones](../app-android.md#building-and-testing) has the build, the signing key and the walk through an emulator.

## Tests on simulators

[`iphone.yml`](https://github.com/Galaxia5987/galaxia-fms/blob/main/.github/workflows/iphone.yml) drives the real app on simulated iPhones on GitHub's Macs, against a simulated
field.

- **A pull request that changes `app/`** runs the parts that the change needs, on one iPhone.
- **Started by hand** (Actions, **iPhone app on simulators**, **Run workflow**) it runs every part on an iPhone SE, 17, 17 Pro Max and an iPad, light and dark. Only
    such a run says that the app is green. Do one before you give a build out.

The run's artifact `report` has each fault with its picture. [`app/e2e/README.md`](https://github.com/Galaxia5987/galaxia-fms/blob/main/app/e2e/README.md) says how to add a part and how to run them on
a Mac of your own. `app/e2e-ids.md` lists what a test can press: add to it with a new control.

`modules/field-link/test/run.sh` tries the encrypted connection on a Mac.

**What simulators cannot show:** the camera and its codes, the question about the local network, a real Wi-Fi, a locked phone. Try those on a real
phone.
