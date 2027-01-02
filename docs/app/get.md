---
title: Get the app
description: How a team gets the Galaxia app today - building the iPhone app with your own accounts, or giving out the Android app from the field's computer.
---

# Get the app

This page is for whoever brings the app to a team. It says what is possible today, because neither Apple's App Store nor
Google Play has the app.

| Phone | How your team gets it |
|---|---|
| iPhone, iPad | You build it from the source with your own Apple and Expo accounts, and give it out with Apple's TestFlight |
| Android | You build one file, and your field's computer gives it to the phones on its Wi-Fi. No account at Google is needed to try it |
| Neither | Use Galaxia's own pages in the phone's browser. Many of them, such as Practice, fit a phone |

## You may not need it

Open `http://10.0.100.5:8080` in the phone's browser while it is on the field's Wi-Fi. `10.0.100.5` is the usual address of the field's
computer. That gives you the FMS's own pages with nothing to install. What only the app has: a stop bar on every screen, checking
that it talks to the right field, the demo field, and the stopwatch that needs no field.

## iPhone and iPad

Galaxia's own builds are in TestFlight, Apple's program for trying apps, for the team that makes Galaxia. **There is no public
invitation, so you cannot install that one.** Where Galaxia's pages say "from TestFlight", it means the build of your own team.

> [!NOTE]
> Nobody has told us yet that they built the app with their own accounts. The steps are what our own build does, with your names
> in place of ours. Tell us how it went: [the project's issues](https://github.com/Galaxia5987/galaxia-fms/issues).

**What you need**

- A membership of the [Apple Developer Program](https://developer.apple.com/programs/enroll/), 99 US dollars a year. A school or a
  non-profit can ask Apple for [a fee waiver](https://developer.apple.com/help/account/membership/fee-waivers/).
- An account at [Expo](https://expo.dev), whose computers build the app. [Its prices](https://expo.dev/pricing) include a free plan.
  You do not need a Mac.
- A computer with [Node.js](https://nodejs.org) 22 and Git.
- iPhones and iPads with iOS 16.4 or newer.

Then follow [Build the iPhone app with your own accounts](build.md#the-iphone-app-with-your-own-accounts).

**Giving it to your team.** In TestFlight, up to 100 people of your own App Store Connect team can have a build at once. Up to 10,000
others can be invited, after Apple has looked at the build. Each person installs Apple's TestFlight app first and
opens your invitation there. A build stops working after 90 days, so make a new one before that
([Apple's overview](https://developer.apple.com/help/app-store-connect/test-a-beta-version/testflight-overview/)).

## Android

It is the same app, for Android 8 and newer. The file is not among Galaxia's downloads, so you make it once:

1. Fork the repository on GitHub, open **Actions** in your fork and switch the workflows on.
1. Choose **Android app**, then **Run workflow**. The build takes about half an hour.
1. Open the finished run and download `galaxia-android` under **Artifacts**. GitHub keeps it for 30 days. Unpack it: inside is
   `galaxia-android.apk`.
1. Put it on the field's computer, and let the phones scan the code there: [The app on Android phones](../app-android.md).

> [!WARNING]
> A file built this way is signed with a key that everybody has. It is good for trying. Before the whole team gets it,
> [make a key of your own](../app-android.md#the-key-it-is-signed-with), or somebody else's app could take its place.

## Which Galaxia it needs

The app needs Galaxia 1.2.0 or newer on the field's computer. With an older one it says that it is too old. Screens that an older Galaxia does
not have are left out, so build the app and run the field from the same release, and update both together.

## Where next

[Connect to a field](connect.md), or first [look around without one](connect.md#look-around-without-a-field).
