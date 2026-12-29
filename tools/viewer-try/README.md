# The recordings viewer on Windows

The camera program, its viewer and the driver station app are written and tested on Linux and used on Windows. This tries
them there: `.github/workflows/viewer-windows.yml` runs it on GitHub's Windows computer when their files change in a pull
request, and by hand under Actions > Recordings viewer on Windows, where another branch can be named.

| Part | What it does |
|---|---|
| `recording` | A robot is enabled again and again; every enable has to be on the film of every camera, and every film readable to its end. Then all camera programs are held still for 25 seconds in the middle of a recording. |
| `viewer` | Every page in a window of WebView2, at 1366x768 and 1920x1080; six films together, measured on a number painted into each picture; a log file through Windows' own dialog; the driver station app; which ports are open to the network. |

The programs lie in a folder with spaces and Hebrew letters, and the films on another drive in such a folder.

**What a run says.** `report.md` is on the run's page, and `viewer-windows-...` below it has the pictures of the whole
screen and what each program said. A *sure* check that does not hold fails the run. What depends on the computer's speed is
written down without a verdict. A page that this version does not have is named as missing.

**What it cannot say.** GitHub's computer has no graphics card, so films are decoded and drawn by the processor. It has no
real camera, robot or Studio. It does not sleep: programs that are held still keep their network and clock. It is a Windows
Server, which does not ask the firewall's question; the run only says which ports would make an ordinary Windows ask. It
has one screen of ordinary scale.

On Linux the same runs without what only Windows has, in Chromium:

```
go build -o /tmp/programs/ . ./cmd/galaxia-camera ./cmd/galaxia-ds ./tools/viewer-try/helper
cp "$(which ffmpeg)" "$(which ffprobe)" /tmp/programs/
npm install --no-save --no-package-lock --prefix tools/viewer-try playwright-core@1.56
ENABLES=3 node tools/viewer-try/try.mjs recording /tmp/programs . /tmp/results
ONLY="Six films" node tools/viewer-try/try.mjs viewer /tmp/programs . /tmp/results
```

A new page of the viewer goes into `PAGES` in `try.mjs`, and one that plays films into `PLAYERS`.
