// Everything the cameras page needs, for its test: the receiver with simulated cameras, one more computer with a camera
// that can drop out, and a stand-in for the follow program.

const { execFileSync, spawn } = require("node:child_process");
const { once } = require("node:events");
const fs = require("node:fs");
const http = require("node:http");
const os = require("node:os");
const path = require("node:path");

// Not the usual 8791 and 8793, so that a camera program that runs on this computer is left alone.
const PORT = 18791, SETUP_PORT = 18793;
// The receiver asks the follow program at this address and no other.
const FOLLOW_PORT = 8794;

const CAMERAS = ["demo-1", "demo-2"];
const DROPS = "gate";  // The camera on the other computer, which is called "gate-pc".

async function listen(server, port) {
  server.listen(port, "127.0.0.1");
  await once(server, "listening");
  return server.address().port;
}

class Stack {
  constructor() {
    this.address = `http://localhost:${PORT}`;
    this.orders = [];           // What reached the follow program, whoever sent it.
    this.followAnswers = true;  // false: it takes no orders, as when it is stuck.
    this.programs = new Set();
    this.log = "";
  }

  async start() {
    this.folder = fs.mkdtempSync(path.join(os.tmpdir(), "galaxia-cameras-page-"));
    this.program = path.join(this.folder, process.platform === "win32" ? "galaxia-camera.exe" : "galaxia-camera");
    execFileSync("go", ["build", "-o", this.program, "./cmd/galaxia-camera"],
      { cwd: path.join(__dirname, "../.."), stdio: "inherit" });
    // First of all: with the real follow program on this computer, the test's orders would go to a real robot.
    try {
      this.follow = http.createServer((request, response) => this.answerAsFollow(request, response));
      await listen(this.follow, FOLLOW_PORT);
    } catch (problem) {
      this.follow = null;
      throw new Error(`Port ${FOLLOW_PORT} is taken. Close the follow program before this test.`, { cause: problem });
    }
    // Another web site, as far as the browser is concerned.
    this.other = http.createServer((_, response) => {
      response.setHeader("Content-Type", "text/html");
      response.end("<!DOCTYPE html><title>Another site</title>");
    });
    this.otherAddress = `http://localhost:${await listen(this.other, 0)}`;
    this.run("demo", "-cameras", String(CAMERAS.length), "-port", String(PORT),
      "-folder", path.join(this.folder, "pictures"), "-receive-options", "-phone-port 0");
    this.plugIn();
  }

  // The stand-in takes any order from anyone, so that what is refused was refused by the receiver.
  answerAsFollow(request, response) {
    const answer = (code, what) => {
      response.writeHead(code, { "Content-Type": "application/json" });
      response.end(JSON.stringify(what));
    };
    if (request.method === "POST") {
      let body = "";
      request.on("data", piece => { body += piece; });
      request.on("end", () => {
        this.orders.push(body);
        answer(this.followAnswers ? 200 : 500, {});
      });
    } else if (request.url === "/status.json") {
      // As status() in field-devices/follow/follow.py.
      answer(200, {
        says: "I follow number 1.", mode: "follow", held: true, look_only: false, connected: true, voice: "on", speed: 12,
        velocity: [0, 0], robot: [2, 1, 0], goal: null, area: null, people: [{ number: 1, place: [3, 1], leader: true }],
        things: [], cameras: [], log: [["12:00:00", "I follow number 1."]], spoken: [],
      });
    } else {
      answer(404, {});
    }
  }

  // Starts the other computer's camera program.
  plugIn() {
    const settings = path.join(this.folder, "gate-pc");
    fs.mkdirSync(settings, { recursive: true });
    fs.writeFileSync(path.join(settings, "settings.json"), JSON.stringify({
      id: "gate-pc", name: DROPS, set_up: true, add_plugged: false, to: [`127.0.0.1:${PORT}`],
      cameras: [{ name: DROPS, kind: "simulated", id: "2", device: "Simulated camera", on: true, allowed: true }],
    }));
    this.gate = this.run("run", "-settings", settings, "-page-port", String(SETUP_PORT));
  }

  // Ends it by force, as when its plug is pulled.
  async pullThePlug() {
    await this.end(this.gate, "SIGKILL");
  }

  run(...options) {
    // In a group of its own, so that the ffmpeg it starts ends with it.
    const program = spawn(this.program, options, { detached: process.platform !== "win32", stdio: ["ignore", "pipe", "pipe"] });
    for (const output of [program.stdout, program.stderr]) {
      output.on("data", text => { this.log += `[${options[0]}] ${text}`; });
    }
    this.programs.add(program);
    program.on("exit", (code, signal) => {
      this.programs.delete(program);
      this.log += `[${options[0]}] ended: ${signal ?? code}\n`;
    });
    return program;
  }

  async end(program, signal) {
    if (!this.programs.has(program)) return;
    const ended = once(program, "exit");
    if (process.platform === "win32") execFileSync("taskkill", ["/pid", String(program.pid), "/t", "/f"]);
    else process.kill(-program.pid, signal);
    await ended;
  }

  async stop() {
    for (const program of [...this.programs]) await this.end(program, "SIGTERM");
    for (const server of [this.follow, this.other]) {
      server?.close();
      server?.closeAllConnections();
    }
    if (this.folder) fs.rmSync(this.folder, { recursive: true, force: true, maxRetries: 5 });
  }
}

module.exports = { CAMERAS, DROPS, Stack };
