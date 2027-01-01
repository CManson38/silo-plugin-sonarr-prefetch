## Prefetch 0.3.1

### Bug fixes

- Fix Prefetch staying on **Waiting for playback** on Silo 0.24.2 by handling Silo's playback lifecycle events.
- Fix episodes being skipped when Silo returns the show name as `series_title`. Prefetch also accepts `series_name` from older Silo builds.
- Recheck eligible playback every 10 seconds while it is below the configured threshold. Reaching the threshold can now trigger a search during uninterrupted playback.
