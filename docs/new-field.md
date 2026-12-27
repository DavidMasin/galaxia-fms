# Setting up a new field

**Setup → Set up step by step** leads through everything a new field needs, in order. The home page offers it until every
step is done or left out. You can stop at any time: what is done is read from the field itself, so the guide goes on where
the field is, also if you did a step without it.

![The guide](images/setup-guide.jpg)

| Step | What you do | It is done when | More |
|------|-------------|-----------------|------|
| 1. Name the field | Type a name, or save the usual one | You saved a name | [accounts.md](accounts.md) |
| 2. Make the owner's account | Name, username, password | There is an account with the admin role | [accounts.md](accounts.md) |
| 3. Connect a phone | Scan the code with the Galaxia app and sign in | Somebody is signed in with the app | [accounts.md](accounts.md) |
| 4. Add the first device | Choose a ready-made device and build it, or use a simulated one | A device was let in | [devices.md](devices.md#field-electronics) |
| 5. Let something happen by itself | Pick a ready-made automation that fits the device | The active game has an automation that is on | [automation.md](automation.md) |
| 6. Play a match without robots | Clear the field and press "Play it now" | A rehearsal ran to its end; an aborted one does not count | [automation.md](automation.md) |

- Do the first two steps on the field's own computer, at `http://localhost:8080/setup/guide`. From another device the
  owner's account takes the setup code that the field's computer shows on Setup → Accounts.
- **Not now** leaves a step out, and **Put it back** takes that back.
- The pages a step leads to have a line on top with the way back. It is only in the browser tab that came from the guide.
- With HTTPS in the FMS, step 3 also shows the check code of the field's certificate. Without it, the step says that what
  the phone sends can be read by others on the Wi-Fi.
- After the rehearsal its result is still on Match play. Discard it before the first real match.
- The guide is for admins and technicians. A technician can do steps 4 and 5; the first three take an admin,
  and the rehearsal takes somebody who may run matches.
