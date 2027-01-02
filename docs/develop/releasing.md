---
title: How a release is made
description: The steps of a Galaxia FMS release, from the version number to the signature that the Update button asks for.
---

# How a release is made

This page is for the people who may put changes on `main`. GitHub builds the release; a person decides that there is one, and
signs it.

You need the right to push to `main`, and for the signature the signing key, which only one person has.

1. **Write the notes** in `docs/releases/v<version>.md`, in the same change as step 2. They become the text of the release on
    GitHub and a page under [What is new](../releases/index.md). Say first which computer needs the release, and say plainly what
    was not tried on real equipment. Without the file, the release gets a general text.
2. **Change the number** in the file `VERSION`, without a `v`, such as `1.7.0`. Add a line for the version to
    `docs/releases/index.md`.
3. **Merge to `main`.** The workflow
    [Create Release](https://github.com/Galaxia5987/galaxia-fms/blob/main/.github/workflows/release.yml) starts because `VERSION`
    changed. It builds the programs for Windows, Linux and macOS, the setup programs and the kits, writes the checksums, and
    publishes the release with its tag. It stops with an error if that version is already released.
4. **Sign it.** Until then, the Update button of an installed Galaxia does not install the release and says "not signed yet".
    The steps are in [Signing a release](../installing.md#signing-a-release). The key and its password never go to GitHub.

> [!WARNING]
> A change of `VERSION` on `main` publishes a release at once, for everybody. In any other pull request, leave it as it is.

## Next

- [What is new](../releases/index.md)
- [How the setup programs are tested](../installing.md#for-developers)
