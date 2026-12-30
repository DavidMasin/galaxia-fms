# Test IDs

What a test on a simulator can press or read, by file. Every screen also has `screen.<id>`.

| File | Screen | IDs |
|---|---|---|
| `app/(tabs)/event/alliances.tsx` | `screen.alliances` | `alliances.bracket`, `alliances.selection` |
| `app/(tabs)/event/correct/[id].tsx` | `screen.correct` | `correct.before`, `correct.error`, `correct.foul.<alliance>.<type>`, `correct.foul.<id>.remove`, `correct.page`, `correct.problem`, `correct.save`, `correct.score`, `correct.startOver`, and those of `components/score-controls.tsx` |
| `app/(tabs)/event/index.tsx` | `screen.event` | `event.alliances`, `event.last`, `event.logs`, `event.matches`, `event.queue`, `event.rankings`, `event.review`, `event.teams` |
| `app/(tabs)/event/logs.tsx` | `screen.logs` | `log.<station>.<team>`, `logs.day.<now, today, yesterday>`, `logs.none`, `logs.open`, `logs.team` |
| `app/(tabs)/event/match/[id].tsx` | `screen.matchDetail` | `matchDetail.correct`, `matchDetail.log.<station>`, `matchDetail.show` |
| `app/(tabs)/event/matches.tsx` | `screen.matches` |  |
| `app/(tabs)/event/queue.tsx` | `screen.queue` | `queue.<TeamId>`, `queue.error`, `queue.join`, `queue.make`, `queue.note`, `queue.team` |
| `app/(tabs)/event/rankings.tsx` | `screen.rankings` | `rank.<team>` |
| `app/(tabs)/event/robot.tsx` | `screen.robotLog` | `robot.verdict` |
| `components/robot-chart.tsx` |  | `robot.chart`, `robot.chart.value` |
| `app/(tabs)/event/review.tsx` | `screen.review` |  |
| `app/(tabs)/event/team/[id].tsx` | `screen.team`, `screen.team.edit` | `team.<key>`, `team.delete`, `team.edit`, `team.logs`, `team.save` |
| `app/(tabs)/event/teams.tsx` | `screen.teams` | `team.<id>`, `teams.add`, `teams.search` |
| `app/(tabs)/field/[station].tsx` | `screen.station` | `station.bypass`, `station.release`, `station.stop` |
| `app/(tabs)/field/index.tsx` | `screen.home` | `home.cameras`, `home.clearFaults`, `home.devices`, `home.fieldStop`, `home.mode`, `home.notReady`, `home.practice`, `home.ready`, `home.stations`, `home.stopNote`, `home.stopNote.ok`, `home.tournament`, `station.<id>` |
| `app/(tabs)/match/displays.tsx` | `screen.match.displays` | `displays.audience`, `displays.stations` |
| `components/match-control.tsx` | `screen.match` | `match.commit`, `match.discard`, `match.displays`, `match.drive`, `match.endTimeout`, `match.error`, `match.load`, `match.logs`, `match.notReady`, `match.practice`, `match.signalReset`, `match.signalVolunteers`, `match.start`, `match.teams`, `match.timeout` |
| `app/(tabs)/match/load.tsx` | `screen.match.load` | `load.notNow`, `load.toMatch`, `match.loadTest` |
| `app/(tabs)/match/practice.tsx` | `screen.match.practice` | `practice.<station>`, `practice.clear`, `practice.error`, `practice.load`, `practice.notNow`, `practice.toMatch`, `practice.twice` |
| `app/(tabs)/match/teams.tsx` | `screen.match.teams` | `teams.<station>`, `teams.error`, `teams.save` |
| `app/(tabs)/match/timeout.tsx` | `screen.match.timeout` | `timeout.minutes`, `timeout.preset`, `timeout.start` |
| `app/(tabs)/more/about.tsx` | `screen.about` |  |
| `app/(tabs)/more/account.tsx` | `screen.account` | `account.current`, `account.error`, `account.name`, `account.password`, `account.saveName`, `account.savePassword`, `account.signOut` |
| `app/(tabs)/more/accounts/[id].tsx` | `screen.accountEdit` | `accountEdit.approve`, `accountEdit.delete`, `accountEdit.disable`, `accountEdit.ends.<choice>`, `accountEdit.error`, `accountEdit.name`, `accountEdit.password`, `accountEdit.right.<permission>`, `accountEdit.rights`, `accountEdit.role`, `accountEdit.save`, `accountEdit.team`, `accountEdit.username` |
| `app/(tabs)/more/access/index.tsx` | `screen.access` | `access.asking.<key>`, `access.asking.<key>.yes`, `access.computers`, `access.device.<mac>`, `access.error`, `access.noNetwork`, `access.older`, `access.open`, `access.person.<username>`, `access.station.<key>` |
| `app/(tabs)/more/access/[mac].tsx` | `screen.accessDevice` | `accessDevice.<thing>`, `accessDevice.choose.<thing>.<choice>`, `accessDevice.ends.<choice>`, `accessDevice.error`, `accessDevice.fixed`, `accessDevice.from.<mac>`, `accessDevice.name`, `accessDevice.needed`, `accessDevice.preset.<id>`, `accessDevice.save`, `accessDevice.setup`, `accessDevice.signOut`, `accessDevice.unguard` |
| `app/(tabs)/more/add-device.tsx` | `screen.addDevice`, `screen.addDevice.name` | `addDevice.<id>`, `addDevice.error`, `addDevice.identify`, `addDevice.name`, `addDevice.place`, `addDevice.save`, `addDevice.waiting`, `addDevice.web` |
| `app/(tabs)/more/channel.tsx` | `screen.channel`, `screen.channel.job` | `channel.change`, `channel.clear`, `channel.does`, `channel.error`, `channel.failed`, `channel.show`, `channel.value`, `channel.worked`, `job.<id>`, `job.answer.<question>`, `job.answer.<question>.<choice>`, `job.cancel`, `job.error`, `job.other`, `job.save` |
| `app/(tabs)/more/check.tsx` | `screen.check` | `check.<device>.<channel>`, `check.<device>.<channel>.<show, worked, failed>`, `check.end`, `check.ended`, `check.error`, `check.left`, `check.start` |
| `app/(tabs)/more/accounts/index.tsx` | `screen.accounts` | `account.<username>`, `accounts.add`, `accounts.invite` |
| `app/(tabs)/more/audit.tsx` | `screen.audit` |  |
| `app/(tabs)/more/automations.tsx` | `screen.automations` | `automation.<id>`, `automations.change`, `automations.changeBound`, `automations.error`, `automations.outputsOff`, `automations.outputsOn`, `automations.pause`, `automations.paused`, `automations.resume`, `check.<id>` |
| `app/(tabs)/more/cameras.tsx` | `screen.cameras` | `camera.<name>`, `camera.<name>.picture` |
| `app/(tabs)/more/device/[id].tsx` | `screen.device` | `device.approve`, `device.channel.<channel>`, `device.clearFaults`, `device.delete`, `device.identify`, `device.name`, `device.required`, `device.restart`, `device.save` |
| `app/(tabs)/more/devices.tsx` | `screen.devices` | `device.<id>`, `devices.add`, `devices.check` |
| `app/(tabs)/more/index.tsx` | `screen.more` | `more.about`, `more.access`, `more.account`, `more.accounts`, `more.audit`, `more.automations`, `more.cameras`, `more.devices`, `more.backup`, `more.backup.error`, `more.backup.saved`, `more.fields`, `more.health`, `more.invites`, `more.mode`, `more.notices`, `more.programming`, `more.signedIn`, `more.timer`, `more.tournament`, `page.<pop>` |
| `app/(tabs)/more/invites.tsx` | `screen.invite`, `screen.invites` | `invite.another`, `invite.code`, `invite.ends.<choice>`, `invite.make`, `invite.name`, `invite.role` |
| `app/(tabs)/more/mode.tsx` | `screen.mode` | `mode.<id>`, `mode.<id>.switch`, `mode.cancel`, `mode.confirm`, `mode.undo` |
| `app/(tabs)/more/recordings/index.tsx` | `screen.films` | `film.<id>`, `films.doglog.problem`, `films.doglog.waiting`, `films.mark`, `films.marked`, `films.none`, `films.only.<all, kept>`, `films.silent` |
| `app/(tabs)/more/recordings/[id].tsx` | `screen.film` | `film.cameras`, `film.doglog`, `film.doglog.error`, `film.doglog.open`, `film.doglog.run`, `film.gone`, `film.kept`, `film.robot.<id>` |
| `app/(tabs)/more/notices/index.tsx` | `screen.notices` | `notices.list`, `notices.none`, `notices.one.<key>`, `notices.phone` |
| `app/(tabs)/more/notices/phone.tsx` | `screen.noticesPhone` | `noticesPhone.apple`, `noticesPhone.closed`, `noticesPhone.error`, `noticesPhone.fieldNot`, `noticesPhone.refused`, `noticesPhone.settings`, `noticesPhone.switch`, `noticesPhone.waysFailed`, `noticesPhone.wifi` |
| `app/(tabs)/more/programming/index.tsx` | `screen.programming` | `programming.batteries`, `programming.bench`, `programming.check`, `programming.computers`, `programming.journal`, `programming.live`, `programming.none`, `programming.recordings`, `programming.robot.none`, `programming.values` |
| `components/robot-now.tsx` |  | `programming.battery`, `programming.code`, `programming.console`, `programming.error`, `programming.holder`, `programming.holder.note`, `programming.holder.set`, `programming.mark`, `programming.mark.error`, `programming.mark.text`, `programming.marked`, `programming.record`, `programming.recording`, `programming.robot`, `programming.state` |
| `app/(tabs)/more/programming/computers.tsx` | `screen.computers` | `computers.code.<key>`, `computers.ends.<key>.<week, tonight, never>`, `computers.error`, `computers.how`, `computers.let.<key>`, `computers.letIn.<key>`, `computers.none`, `computers.noneWaiting`, `computers.refuse.<key>`, `computers.said`, `computers.sameName.<key>`, `computers.takeOff.<key>`, `computers.waiting.<key>` |
| `app/(tabs)/more/programming/values.tsx` | `screen.values` | `values.old`, and those of `components/robot-values.tsx` |
| `components/robot-values.tsx` |  | `values.<name>`, `values.chart.<name>`, `values.charts`, `values.none`, `values.search` |
| `app/(tabs)/more/programming/recordings.tsx` | `screen.recordings` | `recording.<id>`, `recordings.none`, `recordings.only.<all, starred>` |
| `app/(tabs)/more/programming/recording/[id].tsx` | `screen.recording` | `recording.compare`, `recording.error`, `recording.note`, `recording.result.<none, good, bad>`, `recording.save`, `recording.star`, `recording.title`, and those of `components/robot-values.tsx` |
| `app/(tabs)/more/programming/bench.tsx` | `screen.bench` | `bench.empty`, `bench.error`, `bench.giveBack`, `bench.inMatch`, `bench.isLamp`, `bench.measurement.<id>`, `bench.notLamp`, `bench.mayRobot.<yes, no>`, `bench.none`, `bench.output.<device>/<channel>`, `bench.output.open`, `bench.robot.<on, off>`, `bench.sensor.<device>/<channel>`, `bench.set.<choice>`, `bench.set.show`, `bench.set.words`, `bench.stopwatch.<id>`, `bench.stopwatch.<id>.<clear, delete, last>`, `bench.stopwatch.new`, `bench.zero` |
| `app/(tabs)/more/programming/live.tsx` | `screen.live` | `live.battery`, `live.batteryLine`, `live.choose`, `live.error`, `live.mark`, `live.marked`, `live.none`, `live.nothing`, `live.state`, `live.value.<item>`, `live.values` |
| `app/(tabs)/more/programming/choose.tsx` | `screen.choose` | `choose.<item>`, `choose.search`, `chosen.<item>` |
| `app/(tabs)/more/programming/compare.tsx` | `screen.compare` | `compare.align.<start, auto, teleop>`, `compare.both`, `compare.differences`, `compare.none`, `compare.other`, `compare.with.<id>`, and those of `components/robot-values.tsx` |
| `app/(tabs)/more/programming/check.tsx` | `screen.robotCheck` | `robotCheck.<id>`, `robotCheck.empty`, `robotCheck.error`, `robotCheck.measure`, `robotCheck.measured`, `robotCheck.none`, `robotCheck.whole` |
| `app/(tabs)/more/programming/code.tsx` | `screen.code` | `code.day.<today, before>`, `code.empty`, `code.entry.<id>`, `code.error`, `code.none`, `code.note`, `code.now`, `code.open.<id>`, `code.recording.<id>`, `code.saveNote` |
| `app/(tabs)/more/programming/batteries.tsx` | `screen.batteries` | `batteries.advice`, `batteries.current`, `batteries.empty`, `batteries.error`, `batteries.guess`, `batteries.none`, `batteries.question`, `batteries.said`, `batteries.same`, `batteries.scan`, `battery.<id>` |
| `app/(tabs)/more/programming/battery-scan.tsx` | `screen.batteryScan` | `batteryScan.allow`, `batteryScan.hint` |
| `app/(tabs)/more/programming/stopwatch.tsx` | `screen.stopwatch` | `stopwatch.<start, stop>.<device>/<channel>/<on, off>`, `stopwatch.error`, `stopwatch.name`, `stopwatch.save` |
| `app/(tabs)/more/timer.tsx` | `screen.timer` | `timer.clock`, `timer.reset`, `timer.start` |
| `app/(tabs)/more/web.tsx` | `screen.web` |  |
| `app/(tabs)/score/[panel].tsx` | `screen.scorePanel` | `score.commit`, `score.message` |
| `app/(tabs)/score/index.tsx` | `screen.score` | `panel.<id>`, `referee.head`, `referee.line`, `referee.name` |
| `app/(tabs)/score/referee.tsx` | `screen.referee` | `called.<id>`, `called.<id>.remove`, `called.<id>.robot`, `card.<station>`, `foul.<id>.<id>`, `referee.commit`, `referee.done`, `referee.mark`, `referee.message`, `referee.reset`, `referee.volunteers` |
| `app/fields.tsx` | `screen.fields` | `field.<id>`, `field.found`, `fields.address`, `fields.connect`, `fields.demo`, `fields.error`, `fields.insideDemo`, `fields.join`, `fields.leaveDemo`, `fields.looking`, `fields.scan`, `fields.stopwatch`, `fields.trouble` |
| `app/join.tsx` | `screen.join` | `join.add`, `join.address`, `join.away`, `join.code`, `join.error`, `join.name`, `join.next`, `join.password`, `join.submit`, `join.username` |
| `app/login.tsx` | `screen.login` | `login.away`, `login.error`, `login.fields`, `login.join`, `login.password`, `login.request`, `login.setup`, `login.submit`, `login.username` |
| `app/request.tsx` | `screen.request` | `request.error`, `request.name`, `request.password`, `request.sent`, `request.submit`, `request.team`, `request.username` |
| `app/scan.tsx` | `screen.scan` | `scan.allow` |
| `app/setup.tsx` | `screen.setup` | `setup.code`, `setup.error`, `setup.fieldName`, `setup.name`, `setup.password`, `setup.submit`, `setup.username` |
| `components/connection.tsx` |  | `connection.fields`, `connection.lost`, `connection.settings`, `connection.signIn` |
| `components/trouble.tsx` |  | `trouble.scan`, `trouble.settings` |
| `components/match-list.tsx` |  | `match.<shortName>`, `matches.kind`, `matches.team` |
| `components/match.tsx` |  | `match.clock`, `match.state`, `match.time` |
| `components/score-controls.tsx` |  | `<id>.minus`, `<id>.plus`, `<id>.value`, `score.<allianceId>.0.<id>` |
| `components/stop.tsx` |  | `stop.<station>`, `stop.again`, `stop.bar`, `stop.barWarning`, `stop.close`, `stop.failed`, `stop.kind`, `stop.match`, `stop.sheet` |
| `components/tab-bar.tsx` |  | `tab.<tab>` |
| `components/ui.tsx` |  | `screen.<id>`, `<password field>.show` |
| `store/dialog.tsx` |  | `dialog`, `dialog.cancel`, `dialog.confirm` |
| `components/motion.tsx` |  | `motion.allow`, `motion.locked`, `motion.stop` |
| `app/(tabs)/more/health.tsx` | `screen.health` | `health.<id>` |
| `app/(tabs)/more/signed-in.tsx` | `screen.signedIn` |  |
| `app/(tabs)/more/automation/[id].tsx` | `screen.automation` | `automation.end`, `automation.error`, `automation.run`, `automation.state`, `automation.switch` |
| `components/sessions.tsx` |  | `session.<id>` |
| `components/field-line.tsx` |  | `field.line`; in the demo `demo.leave`, `demo.line` |
| `components/tab-stack.tsx` |  | `demo.mark`, in the demo only |
| `components/screen-guard.tsx` |  | `screen.broken`, `screen.broken.again` |
| `components/alerts.tsx` |  | `alert`, `alert.close` |
| `components/drive.tsx` | `screen.drive` | `drive.busy`, `drive.chooseRobots`, `drive.clock`, `drive.control`, `drive.cycles`, `drive.driver.<name>`, `drive.driverName`, `drive.driverSave`, `drive.end`, `drive.error`, `drive.drill.<id>`, `drive.driverStops`, `drive.last`, `drive.last.against`, `drive.last.best`, `drive.last.result`, `drive.mark`, `drive.minutes.<minutes>`, `drive.note`, `drive.note.field`, `drive.note.save`, `drive.note.text`, `drive.notHeld`, `drive.offline`, `drive.older`, `drive.part.<id>`, `drive.prepare`, `drive.problem`, `drive.robots`, `drive.runs`, `drive.score`, `drive.start`, `drive.state`, `drive.stopwatch`, `drive.target`, `drive.time`, `drive.toMatch`, `drive.unmark`, `drive.waiting` |
| `app/(tabs)/match/robots.tsx` | `screen.robots` | `robots.<station>`, `robots.error`, `robots.save`, `robots.twice` |
| `app/(tabs)/match/runs.tsx` | `screen.runs` | `run.<id>`, `runs.driver.<name>`, `runs.none`, `runs.summary` |
| `app/(tabs)/match/run/[id].tsx` | `screen.run` | `run.cycles`, `run.delete`, `run.driver`, `run.error`, `run.log.<station>`, `run.note`, `run.numbers`, `run.result`, `run.save` |
| `components/practice-progress.tsx` | | `progress.chart`, `progress.none`, `progress.value`, `progress.what.<key>` |
| `components/practice-rows.tsx` | | `practice.phoneRuns`, `practice.sounds`, `practice.stopwatch` |
| `components/stopwatch.tsx` | `screen.stopwatch` | `stopwatch.amount.<amount>`, `stopwatch.driver`, `stopwatch.end`, `stopwatch.hint`, `stopwatch.kind.<count, race, clock>`, `stopwatch.known.<name>`, `stopwatch.last`, `stopwatch.last.against`, `stopwatch.last.best`, `stopwatch.last.result`, `stopwatch.note`, `stopwatch.note.field`, `stopwatch.note.save`, `stopwatch.note.text`, `stopwatch.notKept`, `stopwatch.onlyClock`, `stopwatch.press`, `stopwatch.start`, `stopwatch.state`, `stopwatch.time`, `stopwatch.undo` |
| `components/phone-runs.tsx` | `screen.phoneRuns`, `screen.phoneRun` | `phoneRun.<id>`, `phoneRun.delete`, `phoneRun.driver`, `phoneRun.note`, `phoneRun.result`, `phoneRun.save`, `phoneRun.times`, `phoneRuns.driver.<name>`, `phoneRuns.none`, `phoneRuns.onlyHere` |
