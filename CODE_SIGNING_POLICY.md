# Code signing policy

**Status:** EczaKalfa is preparing an application to the SignPath Foundation open source program. Releases are **not signed yet**. This policy applies to signed Windows releases once the application is approved, and the following attribution will then apply:

> Free code signing provided by [SignPath.io](https://about.signpath.io/), certificate by [SignPath Foundation](https://signpath.org/)

## Scope

The only signed artifact is `EczaKalfa.exe`. It is built from this repository by [GitHub Actions](.github/workflows/yayinla.yml) on GitHub-hosted runners. It uses only the Go standard library and Windows system libraries. No third-party binaries are included.

## Team roles

| Role | Member |
|---|---|
| Author (committer) | [@abdullahyvz96-dev](https://github.com/abdullahyvz96-dev) |
| Reviewer (reviews contributions from non-committers) | [@abdullahyvz96-dev](https://github.com/abdullahyvz96-dev) |
| Approver (approves each signing request) | [@abdullahyvz96-dev](https://github.com/abdullahyvz96-dev) |

## Release process

1. Changes are tried in a pharmacy, then committed to `main`.
2. GitHub Actions runs the tests, builds the program and publishes it as the latest release.
3. Releases are not signed yet. Once signing is in place, the approver will approve each signing request manually before release.

## Privacy policy

EczaKalfa does not transfer patient, prescription or report data to other systems. It contacts two networked systems: the Turkish Medicines and Medical Devices Agency (TİTCK) website, to download the public medicine list, and GitHub, to check for and download new versions. Automatic updates can be turned off in Settings. See the full [privacy policy](GIZLILIK.md).

## System changes and uninstalling

The program is installed for the current user only when the user presses **Kur** (Install), and it does not need administrator rights. Starting with Windows is off by default. It can be removed with **Ayarlar > Programı kaldır** (Settings > Uninstall), which can also delete all stored records.

## Reporting a problem

Please open an [issue](https://github.com/abdullahyvz96-dev/eczakalfa/issues). Do not include patient data.
