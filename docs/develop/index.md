---
title: Build, run, test and send a change
description: For developers of Galaxia FMS. Build it from the source, run it without a field, run the tests, and send a change.
---

# Build, run, test and send a change

This page is for people who want to change Galaxia FMS itself. It takes you from an empty folder to a running program, the
tests and a pull request. To only use Galaxia, [install a release](../installing.md) instead: you need none of this.

**You need:**

- [Go](https://go.dev/dl/) 1.26.7 or newer. The file `go.mod` says which version the code asks for.
- [Git](https://git-scm.com/).
- For some of the tests: Node.js, ffmpeg and Linux. Each step says so.

You do not need a field, a switch, a radio or a robot. Everything below runs on one computer.

## Build and run it

1. Get the code:

     ```
     git clone https://github.com/Galaxia5987/galaxia-fms.git
     cd galaxia-fms
     ```

2. Build it. The first time takes a minute or so, as Go downloads the libraries:

     ```
     go build
     ```

     There is now a file `galaxia-fms` in the folder, or `galaxia-fms.exe` on Windows.

3. Start it, in the same folder:

     ```
     ./galaxia-fms -dev
     ```

     On Windows, leave out the `./`. The last line says `Serving HTTP and HTTPS requests on port 8080`.

4. Open <http://localhost:8080>. You see Galaxia's first page.

`-dev` lets driver stations connect on any address. Without it, the FMS starts only on a computer with the address
`10.0.100.5`, which is the one that driver stations look for. Your matches and settings are in `event.db` in the same folder:
delete that file to start from nothing.

> [!WARNING]
> Do not develop on the computer that runs a real field, and do not point a program you just changed at a real robot without
> somebody at the Driver Station, ready to disable it.

**If it does not work:**

| What you see | What to do |
|--------------|------------|
| `go: go.mod requires go >= ...` | Your Go is older and may not fetch a newer one by itself. Install the newest |
| The port is in use | Another Galaxia is running. Close it, or start this one with `-port 8090 -db test.db`. Driver stations can reach only one of the two |
| A page looks broken after you changed it | Start the program in the repository's folder: it reads `templates/` and `static/` from there |

## Run the other programs without a field

Each is in its own folder in `cmd/`. These two stand in for a field and for cameras:

```
go run ./cmd/galaxia-field -simulate
go run ./cmd/galaxia-camera demo -cameras 3
```

The first is Galaxia Field with a pretend radio and switch. The second shows moving test pictures on the cameras page, and needs
ffmpeg. On a Windows computer with a release, `start-simulation.bat` starts everything at once.

There are stand-ins for other things too, such as `go run ./tools/pretend-robot` for a robot's values.
[The map of the code](code-map.md#tools-tests-and-guides) lists them. The phone app has its own steps in
[its guide](../app.md).

## Run the tests

Run these before you send a change. GitHub runs them again on your pull request.

1. **Format** the code, and look for mistakes that Go can find:

     ```
     go fmt ./...
     go vet -composites=false -hostport=false -structtag=false ./...
     ```

     Both should print nothing. The three checks are off because code from Cheesy Arena does not pass them.

2. **Run all Go tests.** This takes some minutes:

     ```
     go test ./...
     ```

     Each line should start with `ok` or end with `[no test files]`. Close any running Galaxia first: one of the tests plays an
     evening of matches on the real program and needs its ports. While you work, run only the part you change, such as
     `go test ./field -run TestName`.

3. **Check the games**, if you changed a game file or the engine:

     ```
     ./galaxia-fms game validate games
     ./galaxia-fms game test games
     ```

4. **Test the JavaScript** of the FMS pages, with Node.js. In PowerShell or the Command Prompt, use Git Bash for this one:

     ```
     node --test static/js/*_test.js
     ```

5. **Test the cameras page in a browser**, if you changed something in `camera/` or `stream/`. It needs Node.js and ffmpeg:

     ```
     cd camera/browser
     npm ci
     npx playwright install chromium
     npm test
     ```

### Play a whole evening

`go test ./...` already has this one. By itself it takes about two minutes, and says what does not work:

```
go run ./tools/rehearsal
```

It starts the real FMS, and plays matches with pretend driver stations, robots, field devices and people with the phone app. Two
more evenings run every program on a pretend network. They need Linux and root:

```
sudo go run ./tools/rehearsal -network
sudo go run ./tools/rehearsal -team
```

The first has sign-ins, a guarded computer and pages of strangers. The second is a programming and practice evening: a new
laptop, robot values, a power cut. Never run a rehearsal on the computer of a real field.

## Send a change

1. Read [the one rule that matters most](one-rule.md), and
     [`AGENTS.md`](https://github.com/Galaxia5987/galaxia-fms/blob/main/AGENTS.md) for how code is written here.
2. Fork the repository on GitHub and make a branch in your fork.
3. Make the change, with a test for it. If it changes what a person sees or types, change the guide in `docs/` in the same
     commit.
4. Write commit messages as a short order, such as "Fix driver station TCP reads".
5. Open a pull request. Say what changed and which tests you ran. Add a picture if a page looks different. Say what you could not
     try on real equipment.
6. Leave the file `VERSION` alone: a new number there [makes a release](releasing.md).

Found a fault and do not want to repair it yourself? Write it in
[the issues](https://github.com/Galaxia5987/galaxia-fms/issues), with what you did, what you expected and what happened.

## Change this site

The site is made from the guides in `docs/`. Every page has a pencil at the top that opens its file on GitHub. To see your
change before you send it:

```
tools/docs-site/build.sh serve
```

Then open <http://localhost:8000>. It needs Python 3.10 or newer. How a page is written, and where a new one goes, is in
[the site's own guide](https://github.com/Galaxia5987/galaxia-fms/blob/main/tools/docs-site/README.md).

## Next

- [A map of the code](code-map.md): where everything lives.
- [The architecture](../architecture.md): how a match runs.
- [The API](../api/index.md), if you want to read the field from a program of your own and change nothing here.
- [Credits and licences](credits.md): what you may do with the code.
