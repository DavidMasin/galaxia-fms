---
title: The app on Android phones
description: Give the Galaxia app to Android phones from the field computer, install it on a phone, sign it with your own key, and what differs from the iPhone.
---

# The app on Android phones

This page is for whoever gives the app to a team with Android phones, and for the students who install it.
The [phone app](app.md) also runs on Android 8 and newer. It is the same app, made from the same code. It is in no store:
the field computer gives it to the phones on its Wi-Fi.

> [!NOTE]
> **Tried on an emulator only.** It has not been installed on a real Android phone yet. Tell us how it went:
> [the project's issues](https://github.com/Galaxia5987/galaxia-fms/issues).

You need the file of the app, made once by you, and the field computer with Galaxia 1.4.0 or newer.

## Putting it on the field computer

1. Make `galaxia-android.apk`: [let GitHub build it in your fork](app/get.md#android), or [build it yourself](#building-and-testing).
1. Copy it to the folder that the page **Android app** in the FMS's menu names when you open it on the field computer. It is
    the folder with the database, so an update of Galaxia leaves the file alone.
1. Open the page again. It now shows a code for phones. Nothing has to be started again.

If the page still says **The app is not on this computer yet**, look at the file's name, letter by letter, and wait until it is copied whole.

## What a student does

1. Join the field's Wi-Fi.
1. Scan the code on the field computer's screen with the phone's camera. The page that opens has the button and the steps.
1. Android asks more than usual, because the app comes from no store:

     - the browser says that the file might be harmful: keep it;
     - Android wants permission for this browser to install unknown apps: allow it, and take it away again afterwards;
     - Google Play Protect may say that it does not know the app, or offer to scan it, which needs internet.

1. Open the app and scan the invitation, which is a second code. From here on everything is as in
    [Connect to a field](app/connect.md).

The words differ from maker to maker. Some phones have a switch of their own that stops all of this, such as Samsung's
Auto Blocker, and a phone that is managed by a school or a parent may refuse.

### How the student knows that it is the field's app

By where the code is: on the field computer's own screen, on the field's Wi-Fi. The page says so, and warns of links in chats. The
page itself comes over plain HTTP, as every page of the FMS to a phone's browser does, so somebody who can change what
passes on the field's Wi-Fi could give another file. The file's SHA-256 is on the page for comparing it with the one in the
GitHub run. After the first time Android itself takes only updates signed by the same key.

### From 2027: Google wants to know who makes an app

Google is bringing in [developer verification](https://developer.android.com/developer-verification) for all apps on phones
with Google's services, from stores or not. It began in four countries on 30 September 2026 and is to be everywhere during 2027; Google
has given no date for single countries. An app from a maker Google does not know can then only be put on a phone by a
longer way in the phone's settings, or from a computer with a cable (adb). For teachers and students Google has a
[free account](https://developer.android.com/developer-verification/guides/limited-distribution) without an identity card,
for up to 50 phones. That needs somebody's Google account, so it is the team's choice, and it needs a key of the team's own.

## The key it is signed with

A build without a key of its own is signed with the one that comes with every React Native project. That is good for trying:
anybody can sign with it, so **such a build could be replaced by somebody else's app that then reads its sign-in**, if a
student installs that. The page **Android app** says so when the file on the field computer is one of these. Before the whole team gets the app, make a key once:

```
keytool -genkeypair -keystore galaxia.keystore -alias galaxia -keyalg RSA -keysize 4096 -validity 10000
```

Keep the file and its password where the team will still find them in years, and never in the repository: without them no
phone takes an update any more. For GitHub, put them in the repository's secrets `ANDROID_KEYSTORE` (the file as base64),
`ANDROID_KEYSTORE_PASSWORD` and `ANDROID_KEY_ALIAS`. A phone with an app signed by the other key has to remove it first, and
its people sign in again.

## What is different from the iPhone app

- **The certificate is checked as strictly.** `modules/field-link/android` sends nothing before the computer has shown the
    field's own certificate, whatever Android or an authority thinks of it, and there is no "continue anyway". Requests, the live connection
    and the stop go this way. The app trusts no authority at all, neither Android's nor one that a school put on a phone.
- **The FMS's own pages** have a web view of the module's own, because the usual one cannot be told of the field's certificate on
    Android. It takes that certificate at the field's address and no other, keeps no sign-in when it is closed, and has Google's Safe
    Browsing off, which would ask Google about addresses. It cannot pick a file to upload, as for the sponsors' pictures: use a computer.
- **A Wi-Fi without internet.** Android then sends everything over the mobile network, where there is no field. The app holds
    on to the Wi-Fi by itself, except when a VPN is on, as the field may be behind it. When Android asks whether to stay on a Wi-Fi
    without internet, say yes.
- **Finding the field by itself** needs no permission on Android before 17, and there not either as long as the app is built for
    Android 16 (`targetSdk` 36). With 37 the app has to ask for the local network first.
- **Back** leads out of a page as the arrow at the top does, and inside an FMS page to the page before.
- The tokens are in Android's Keystore, in nothing else, and backups of the phone leave them out.
- The code scanner is Google's and works on the phone. The parts of it that tell Google how it is used are taken out
    (`plugins/with-android-field.js`).

## Building and testing

```
export ANDROID_HOME=…              # the Android SDK; and a JDK 17 or newer
app/android-test/build_app.sh build        # build/galaxia-android.apk, for phones
app/android-test/build_app.sh build x86_64 # for an emulator on a PC
go build -o build/ . ./cmd/galaxia-field ./app/e2e/seed
app/android-test/emulator.sh build results
```

`build_app.sh` makes `app/android/` anew each time (it is not in the repository), runs the tests of the connection to the field
(`modules/field-link/android/src/test`), and packs the app. `emulator.sh` starts an emulator, installs the app and walks through it
(`run.py`): the first account, the tabs in light and dark, the keyboard, Back, an FMS page, a stop, and somebody else at the
field's address who must get no sign-in. A part's name behind it runs only that part. Without KVM it needs `SLOW=8` and patience.

On GitHub **Android app** does the same. It runs by itself only when something of Android's own changes, and by hand for the rest.

## Where next

[Connect to a field](app/connect.md), or [what the app can do](app/everything.md).
