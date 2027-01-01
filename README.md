# Prefetch for Silo

Automatically request searches for upcoming TV episodes through Sonarr or HolyArrs as you watch in Silo. By default, Prefetch waits until an episode reaches 10% playback progress before monitoring upcoming missing episodes and requesting searches for those that have aired.

Choose an episode lookahead or a search for the entire next season when you play the finale. You can also configure when playback qualifies, which users and series qualify, and an optional second Sonarr instance for 4K content.

## Install

You need a Silo server with plugin support and a working Sonarr or HolyArrs setup, including indexers and a download client. Add the series you want to prefetch to that library first. The HolyArrs backend uses the native API in HolyArrs 1.4.26.

To install from a repository, open **Administration → Plugins → Repositories → Add repository** and use this URL:

```text
https://raw.githubusercontent.com/CManson38/silo-plugin-sonarr-prefetch/main/index.json
```

Name the repository **Sonarr Prefetch**, add it, then select **Prefetch** from the catalog and install. Configure the plugin using steps 3–5 below.

You can also install a release ZIP manually:

1. Download the appropriate ZIP from [GitHub Releases](https://github.com/CManson38/silo-plugin-sonarr-prefetch/releases), or build the packages below. HolyArrs support starts in version 0.3.0.
2. In Silo, open **Administration → Plugins → Install from a file**. Upload the archive for the machine running **Silo**, not your browser:
   - `prefetch-<version>-linux-amd64.zip` for typical Unraid and x86 Docker servers.
   - `prefetch-<version>-linux-arm64.zip` for ARM Linux servers.
   - `prefetch-<version>-darwin-arm64.zip` for Apple Silicon macOS servers.
3. Open **Prefetch** and fill in its settings. Leave **Enable prefetch** off initially.
4. Save, then open **Prefetch status → Test connections**. All configured services must show **Connected**.
5. Enable prefetch and save. Play an episode from an existing Sonarr series. Review **Prefetch status** and Sonarr **Activity**.

Upload the ZIP directly; you do not need to extract it. Archive checksums are included with each release in `SHA256SUMS`. The custom repository above and manual ZIP installation are available independently of the approved community catalog; this plugin is not currently listed there.

## Configure

| Setting | Value |
| --- | --- |
| Silo admin API key | Create an API key owned by an **administrator** and leave its **scopes empty (unrestricted)**. Prefetch reads `GET /api/v2/admin/sessions`; Silo currently has no restricted scope granting that endpoint. `admin:sessions:summary:read` is insufficient. |
| Sonarr URL / API key | Base URL, usually `http://sonarr:8989`, and **Settings → General → Security → API Key**. Reverse proxy base paths are supported. |
| 4K Sonarr URL / API key | Optional second instance. Supply both or leave both empty. Both instances prefetch wherever the series exists, regardless of the playing file's resolution. |
| Use HolyArrs | Switches the plugin to HolyArrs. Turn it off to return to the saved Sonarr connections. |
| HolyArrs URL / API key | Enter the native base URL, such as `https://media.example/holyarrs`, and a native key with `read` and `write` scopes from a HolyArrs library manager. |
| Prefetch mode | **Keep X episodes ahead** is the default for new and existing installations. Choose **Search the entire next season when at the finale** to submit a season search from the finale. |
| Episodes ahead | 1–100, default 2. Counts the next N episodes, including those already available. Shown in episode lookahead mode. |
| Minimum playback progress (%) | 0–100; default 10. Wait until the playing episode reaches 10% before monitoring or searching upcoming episodes. Set 0 for immediate prefetch. |
| Include users / profiles | Empty allows everyone. Otherwise, an account ID, username, profile ID, or profile name must match. |
| Exclude users / profiles | Any matching account/profile ID or name skips that session. Exclusion wins over inclusion. |
| Include tags | Empty allows all series. Otherwise, the series must have at least one matching **tag label**. |
| Exclude tags | A series with any matching tag label is skipped. Exclusion wins over inclusion. |

Lists accept commas or one entry per line. Matching ignores case and surrounding whitespace. Prefer IDs for users/profiles with duplicate names. An account-level exclusion excludes every profile on that account. Tags resolve separately in each Sonarr instance. A failed tag lookup stops processing that instance instead of bypassing its filters.

URLs must be absolute HTTP(S) URLs without embedded credentials, query strings, or fragments. API keys are secret fields in Silo's settings form and travel in headers. The Silo container must have network/DNS access to Sonarr; `localhost` refers to that container. TLS certificates must be trusted by the server.

## Behavior

Prefetch responds to Silo's playback-session events. While an eligible episode is below the threshold, Prefetch rechecks playback progress every 10 seconds on Silo builds that send lifecycle events.

The plugin discovers its own Silo server automatically, so there is no Silo URL to configure. It uses Silo's v2 API and needs an administrator API key to read active sessions.

**Minimum playback progress (%)** controls when prefetching starts. The default is 10%; set it to 0 for immediate prefetch. Stopping before the threshold causes no prefetch. Progress is based on the current position in the episode, so resuming or seeking past the threshold qualifies. If Silo does not know the episode's duration, Prefetch waits until it can determine progress.

Both modes apply user, profile, and tag filters, and require an existing series with an unambiguous matching name in the selected backend. Movies, specials, paused sessions, and incomplete playback metadata are skipped.

### Keep X episodes ahead

Prefetch selects the next N known episodes in season and episode order, continuing across seasons and skipping specials. In Sonarr, it enables series monitoring if needed, then monitors missing episodes individually. It searches aired missing episodes and skips queued downloads and recent searches.

With **episodes ahead = 3**, playing S01E07 checks S01E08, S02E01, and S02E02 when those are the next known episodes. If S01E08 is present, only the other two need monitoring. Unaired episodes are monitored for Sonarr's RSS handling but are not searched early; episodes with no known air date are also not searched.

For HolyArrs, Prefetch uses the show's configured episode order and checks each existing Version independently. It monitors missing copies and searches aired copies by slot ID, so an available HD copy does not stop prefetching a missing 4K copy. Future episodes are monitored without an immediate search. HolyArrs also uses its show, season, and Version settings to determine when background searches can run.

### Search the entire next season when at the finale

The finale is the last known regular episode of the season in the backend's guide. If S01E08 is that finale, reaching the playback threshold on S01E08 submits a native search for season 2. If season 2 has no known episodes or is already available, Prefetch skips the search.

Sonarr monitors the next season's known episodes so a season pack can qualify, then runs `SeasonSearch`. HolyArrs runs its season search across configured Versions. The backend applies its own release and season-pack rules.

Prefetch suppresses duplicate submissions during continuous finale playback and skips recent searches for 15 minutes. This history is kept in process memory, so searches can repeat after restart or across Silo API replicas. Concurrent notifications are serialized. A failing Sonarr instance can retry independently of one that succeeded.

Only the discovered local Silo API and the selected backend receive requests. There is no telemetry. Redirects are refused. Status and errors omit API keys and upstream response bodies. Status and connection-check routes require a Silo administrator.

## Verify on your server

1. Save your settings and use **Prefetch status → Test connections**.
2. Enable prefetch. In episode lookahead mode, choose a series with an aired missing episode in the window. In next-season mode, choose a finale with a known next season that still needs episodes.
3. Play the chosen episode in Silo using an allowed profile and reach the configured progress threshold.
4. Open **Prefetch status** to confirm the episode or season search. Check the backend's activity to see whether it found a suitable release.

Connection checks only read services; they do not change monitoring or request searches. See [TESTING.md](TESTING.md) for automated and live verification details.

If status stays **Waiting for playback**, confirm your Silo build supports plugin event consumers and publishes playback-session events. A 401/403 means the API key/account permissions need checking; use an administrator-owned key with empty scopes. A discovery failure means the host broker or internal URL information is unavailable. A Silo 404 can indicate a build predating the native v2 endpoint. **Series not found** requires aligning Silo's title with a title or alternate title in the selected backend.

## Build and test

Requires Go 1.26 or newer and Python 3 for packaging. The SDK is pinned to `github.com/Silo-Server/silo-plugin-sdk v0.28.0`. No local SDK replacement is needed.

```sh
go test ./...
go vet ./...
go build -o plugin .
./plugin manifest
python3 scripts/build.py
python3 scripts/check_release.py
```

On Windows use `go build -o plugin.exe .`, `.\plugin.exe manifest`, and `python scripts/build.py`. The repository-local compiler, if present, is `.tools/go/bin/go.exe`. Packaging builds static binaries (`CGO_ENABLED=0`) for all three platforms into `dist/`, with uploadable ZIPs and `SHA256SUMS`.

CI runs race tests, vet, formatting checks, manifest introspection, and all platform builds with workspace resolution disabled and no local dependency replacements. It verifies that binary hashes, executable architectures, per-platform manifests, ZIP contents, and catalog entries agree before uploading workflow artifacts. Pushing a version tag matching `manifest.json` (for example `v0.2.1`) publishes a GitHub release after those checks pass. Releases include all three platform ZIPs, raw `plugin-OS-ARCH` binaries, checksum-bearing `manifest-OS-ARCH.json` files, archive checksums in `SHA256SUMS`, binary checksums in `checksums.txt`, and a generated `index.json`.

The release workflow updates the repository's root `index.json` only after publishing its downloads. Catalog entries use per-platform binary hashes and numeric enum values compatible with Silo's catalog reader. The initial v0.2.0 catalog uses binaries extracted from its published ZIPs, so its hashes match the original release rather than a later rebuild.

For approved community releases, the workflow also sends `plugin_release_published` to `Silo-Community/silo-plugins`, using `github.repository` and the release tag. Maintainers configure the `SILO_PLUGINS_DISPATCH_TOKEN` Actions secret with permission to dispatch to that catalog repository. Without the secret, the notification is skipped and release publication still succeeds. A notification does not grant approval; see the [submission checklist and draft](docs/community-submission.md) for the remaining ownership and review steps.

## Support and maintenance

Maintained by [@CManson38](https://github.com/CManson38), also listed in [.github/CODEOWNERS](.github/CODEOWNERS). Report setup problems and bugs through [GitHub Issues](https://github.com/CManson38/silo-plugin-sonarr-prefetch/issues), including your Silo version, plugin version, and sanitized status output. Report vulnerabilities privately as described in [SECURITY.md](SECURITY.md).

## References and license

- [Silo SDK](https://github.com/Silo-Server/silo-plugin-sdk): runtime, configuration, and plugin contracts.
- [Silo event delivery](https://github.com/Silo-Server/silo-server/blob/main/docs/architecture/plugin-event-delivery.md): events, retries, and limits.
- [Scrob example](https://github.com/Joloxx9/silo-plugin-watchprovider-scrob): uses per-profile watch-provider calls; Prefetch uses global events and the admin sessions API.
- [Community catalog](https://github.com/Silo-Community/silo-plugins): approval and distribution.

Licensed under the [MIT License](LICENSE).
