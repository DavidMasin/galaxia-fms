# Notice

Galaxia FMS is a derivative of [Cheesy Arena](https://github.com/Team254/cheesy-arena), the field management
system written by Team 254 (Patrick Fairbank and contributors).

- Cheesy Arena is copyright (c) 2014 Team 254 and is used under the terms in [LICENSE](LICENSE). That file
  and every Team 254 copyright header in the source are kept unchanged.
- The licence permits use and modification for testing, scrimmages, off-season events and evaluation, and
  restricts redistribution of modifications. Read it before reusing this code.
- Galaxia FMS is not affiliated with or endorsed by Team 254 or by FIRST.

## Fonts and icons

- The font Rubik (`look/fonts/`) is copyright the Rubik Project Authors, under the SIL Open Font License in
  [look/fonts/Rubik-OFL.txt](look/fonts/Rubik-OFL.txt).
- The icons in `cmd/galaxia-field/ui/icons.js` are from [Lucide](https://lucide.dev), under the ISC licence, some of them
  from Feather, under the MIT licence. Both are in
  [cmd/galaxia-field/ui/icons-LICENSE.txt](cmd/galaxia-field/ui/icons-LICENSE.txt).

## Libraries of note

The field app contains [wireguard-go](https://git.zx2c4.com/wireguard-go) (MIT licence) and the network stack of
[gVisor](https://gvisor.dev) (Apache License 2.0), for robot keys. WireGuard is a registered trademark of Jason A.
Donenfeld.

## What Galaxia changes

Galaxia keeps Cheesy Arena's match control, driver station communication, network configuration, scheduling,
playoff and publishing code, and replaces the parts that are written for one specific game with a
data-driven game definition engine, a device framework for field electronics, practice modes, an event bus
and API, and new displays. The plan and its progress are in [docs/PLAN.md](docs/PLAN.md).

The history of this repository contains the complete upstream history. Changes made for Galaxia begin after
upstream commit `248d9de` (2026-10-19).
