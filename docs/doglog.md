---
title: Set up DogLog
description: Connect Galaxia to DogLog Cloud and a storage bucket, so that every recording of the robot becomes a run with its log and films.
---

# Set up DogLog: every recording as a run with its films

[DogLog Studio](https://doglog.studio) shows a robot's log and, beside it, the film of the same moment. Galaxia can put
every recording there: the log and the film of each field camera together in one run, lined up in time, through
[DogLog's Cloud API](https://doglog.dev/studio/http-api).

> [!NOTE]
> **Tried with stand-ins only.** All of this ran against a pretended DogLog Cloud and a pretended bucket on one computer. It has
> not run against the real DogLog Cloud, a real Cloudflare bucket or a signed-in Studio yet. [Tell us how it went](https://github.com/Galaxia5987/galaxia-fms/issues).

New to this? [Galaxia and DogLog](doglog/overview.md) says what DogLog is and what you need.

Nothing leaves the driver station PC before you have set this up and turned it on. Recording, the replay page and the
library on that PC work without any of it.

Open **http://localhost:8791/doglog** on the driver station PC, or press **DogLog** on the cameras page. The page has the
steps below, and checks what it can after each one.

![The DogLog page when it is set up: everything is in DogLog, how full the bucket is, and what is sent](images/stream-doglog/doglog-page.png)

## How it fits together

| Where | What is there |
|-------|---------------|
| Driver station PC | The recordings, as always. Galaxia sends from here |
| A bucket of your team at Cloudflare R2 | The logs and films that are sent, and DogLog's key for the API |
| DogLog's Cloud | A list: which files belong to which run, the cameras' names, how film and log fit together |
| DogLog Studio, on any computer of your team | Asks Cloud for the list, and gets logs and films straight from the bucket |

DogLog's Cloud keeps no films. That is why it takes a storage of your own.

## Setting it up

About ten minutes. You need an internet connection on the driver station PC.

1. **Make your team in DogLog Studio.** Open [doglog.studio](https://doglog.studio), press **Cloud** in the sidebar, sign in
    with a passkey, Apple or Google, and press **Create team**. You are its admin.
2. **Make a bucket in Cloudflare.** Sign in at [dash.cloudflare.com](https://dash.cloudflare.com), open **Storage & databases**,
    **R2**, **Overview**, and go through the checkout. Press **Create bucket** and name it, such as `robot-logs`. Do not choose
    a jurisdiction: Studio's choice "Cloudflare R2" cannot open such a bucket (see below).
3. **Let Studio's website into the bucket.** Open the bucket, **Settings**, and under **CORS Policy** press **Add CORS
    policy**. On **JSON**, put in the policy from Galaxia's page and press **Save**. Without it the website can neither play your
    films nor write DogLog's key; only Studio's desktop app can.
4. **Give Galaxia a token.** Back on R2's **Overview**, under **Account Details** beside **API Tokens**, press **Manage**, then
    **Create Account API token**. Name it `Galaxia`, choose **Object Read & Write** and only your bucket. Copy the **Access Key
    ID** and the **Secret Access Key** to Galaxia's page, with the account ID and the bucket's name, and press **Save and check**.
    Cloudflare shows a "Token value" too, which is not needed, and shows the secret only once.
5. **Connect the bucket in Studio.** Make a second token in the same way, named `Studio`. In Studio, **Cloud**, press
    **Configure remote storage**, choose **Cloudflare R2**, and type in the account ID, the bucket and the second token. Leave
    **Use read-only access** off and **Root folder** empty. When it says **Storage connected**, press **Done** and leave Studio open
    for two minutes: it writes its key into the bucket by itself (`.doglog/api-key`).
6. **Press "Check everything".** It goes the whole way with a log of twelve bytes: storage and clock, CORS, token, write and
    read, DogLog's key, DogLog's Cloud, a test run. Then it takes the test run away again. What does not work says what to do.
7. **Read what goes out, look at the cameras' names, and turn it on.**

Do not also turn on Studio's own **Upload logs automatically** for the robot. It sends the finished logs of the
robot's program whole, and not one for each recording, so the same data would be there twice. It also gives the
robot your storage credentials, and anyone who can get at the robot's files could use them. To take that access back, rotate
the credentials: make a new token for Studio in Cloudflare and delete the old one
([DogLog's page about it](https://doglog.dev/studio/relay)).

### Why two tokens

One token would do. With two you can end or replace either in Cloudflare without breaking the other, and replacing the one
in Studio ends DogLog's key, so it is better left alone.

### If Studio looks different

The names of buttons were read again on 2 January 2027, in Cloudflare's documentation and in the program of Studio's website
(2026.9.0), not in a signed-in account. We have not seen: what the checkout asks for, what **Create bucket** asks
beside the name, and Studio's screens with a team in it. If Studio shows a CORS policy that is not the one on Galaxia's page,
take Studio's.

## What leaves the computer, and who can see it

- **To your bucket at Cloudflare:** the robot's logs, with the marks of a run in them, and the films of the field cameras. The films show whoever is in the
    picture. Tell the people at the field. Where the program can blur, step 7 names the cameras whose films are blurred before they
    go. Finding faces misses some: turned away, covered or very small.
- **To DogLog's Cloud:** no films and no logs, but file names and sizes, the cameras' names, how film and log fit
    together, and for each recording its time, length, match, event and team number. A driver's name and the name that somebody
    gave a recording stay here.
- **Two of these are typed by people: the cameras' names and the event.** If a camera is called after a person, give it another
    name for DogLog in step 7, before the first film goes up. The name is also in the film's file name, and what was sent
    keeps the old one.
- **What was typed at a mark** can hold names, so it goes into the logs only with the tick **Send the notes typed at marks to
    DogLog**. Notes that were sent stay there until the log is sent again.
- **DogLog's Cloud can also read the token that you typed in Studio**, unless you turn on **End-to-end encryption** in
    Studio's Cloud page. With that on, whoever loses all signed-in devices and links also loses the shared dashboards and
    the connection. File names and details stay readable for DogLog either way.
- **Who can look:** everybody in your DogLog team, and everybody with a token for the bucket. The bucket itself is private.
- DogLog's [privacy page](https://doglog.dev/studio/privacy) names the services it uses.

Galaxia's token stays on the driver station PC, in the folder where only this Windows user can read. No page and no log shows
it, and it is only ever sent to the bucket that it was typed for. DogLog's key is read from the bucket when it is needed
and not kept on the disk.

## Every day

There is nothing to do. The page says one of these at its top:

| It says | Meaning |
|---------|---------|
| Everything is in DogLog | Nothing waits |
| Sending: 3 to go | On the way. While a robot drives, a film is recorded or a stream is live, sending goes slowly or waits: they come first |
| 2 of the recordings did not arrive | They are listed with the reason, and with **Try again** |
| Nothing arrives | The storage or DogLog's Cloud refuses. What it says is what to do; **Check everything** finds the place |
| Paused | You paused it. What is recorded meanwhile goes later |

**Turn off** ends the sending. Turned on again, only recordings from then on go by themselves. What is in the bucket and in
DogLog stays there in both cases, also with **Forget the storage and its token**.

In Studio's **Logs** the runs are in a list by day. An enable or a recording by hand has its time as its name, a match its number, such
as `Q12`; the event you typed in step 7 stands beside matches of the FMS. DogLog has no field for the name you gave a recording,
so that name is only here.

## Older recordings, and a run that is missing

More about both is in [What is sent, and how to mend it](doglog/sending.md).

- **Older recordings** go up only when you press **Send older recordings**. The window can be closed. It waits while you
    stream or record.
- **Compare now**, under **In step?**, lists what is out of step between this computer, the bucket and DogLog, and what would be done about it.
    Tick what you want and press **Mend**. What somebody changed in Studio is listed too, without a tick.

## When something does not work

| What the check says | Mostly it is |
|---------------------|--------------|
| The storage does not answer | No internet, or a wrong account ID |
| This computer's clock is wrong | The runs would have the wrong time in DogLog. Windows Settings, Time & language, **Sync now** |
| The storage does not take this token | A typing mistake in the bucket's name, or a token for another bucket |
| The token may look, but not write | It was made with **Object Read only** |
| DogLog's key is not in the bucket | Studio was closed too early, was connected read-only ("Cloud API: Off in read-only mode"), has another root folder, or the CORS policy is missing |
| DogLog's Cloud does not take the key | Somebody left the team or the storage was connected anew. Both end the key; Studio writes a new one while an admin has it open |

## What it costs

R2 has 10 GB a month free. After that a GB costs about 2 cents a month (0.0185 dollars for new accounts, by
[Cloudflare's prices](https://developers.cloudflare.com/r2/pricing/) of 2 January 2027; more in
[Room in the cloud](doglog-room.md#what-it-costs)). Looking at films costs nothing for the
amount of data; the number of requests is free up to millions a month.

## Another storage, or a bucket in the EU

Type the storage's whole address (`https://...`) in place of the account ID; any storage with an S3 interface should do. A
bucket with a jurisdiction has the address `https://<account ID>.eu.r2.cloudflarestorage.com`. In Studio, choose **Other
S3-compatible** then, and give the same address. This has not been tried.

## For programmers: the settings file

`doglog.json` lies beside the recordings' `settings.json` and is read with the package `doglog/settings`:

```json
{
  "on": true,
  "on_since": "2027-01-10T17:00:00Z",
  "paused": false,
  "storage": {
    "kind": "s3",
    "endpoint": "https://0123456789abcdef0123456789abcdef.r2.cloudflarestorage.com",
    "region": "auto",
    "bucket": "robot-logs"
  },
  "team": 1234,
  "event": "My event",
  "camera_names": { "field-pc": "Stands" },
  "checked_at": "2027-01-10T16:59:12Z"
}
```

- `settings.Load` gives settings that are off when there is no file or it cannot be read. `Settings.Active()` says whether
    something may be sent now; ask it anew each time.
- `settings.Change` is the only way to write it, so that two parts of the program do not undo each other's changes. `room`
    belongs to `doglog/room`. No secret goes into this file.
- `camera/doglog_page.go` serves the page and lists its addresses; `camera/doglog_check.go` is "Check everything". The parts
    that do the work come in through `DoglogParts`. A program without them shows the steps and says that it cannot send yet.
- The check leaves files under `galaxia/setup-check/` and a run `galaxia-setup-check-...` for a few seconds. If it is cut off
    there, the next check takes them away.
- For a try without the real services, `GALAXIA_DOGLOG_API` allows a storage at an `http://` address.

## Where to go next

- [Try films and DogLog for real](try-for-real.md): the first evening with a real robot, in order.
- [What is sent, and how to mend it](doglog/sending.md): a run that is missing, and deleting.
- [Room in the cloud](doglog-room.md): which films go, how large they are, and what they cost.
- [Open in DogLog Studio](doglog/studio.md): from a film to the graphs at the same second.
