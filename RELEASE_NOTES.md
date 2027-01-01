## Prefetch 0.3.0

- **Search the entire next season when at the finale.** Choose this mode in Prefetch settings to submit a native season search through Sonarr or HolyArrs. For example, if S01E08 is the finale, reaching the configured playback threshold on that episode searches season 2 when it is known and has missing episodes. Prefetch status shows the season searched.
- **Keep X episodes ahead.** This is the default mode. Existing installations use their saved episode count and playback threshold. The episode count appears when this mode is selected.
- **HolyArrs support.** Enable **Use HolyArrs** and enter the native base URL and a library manager API key with read and write scopes. Prefetch uses the HolyArrs 1.4.26 native API and can fill missing copies across Versions, such as HD and 4K.

Both modes use the configured minimum playback progress, which defaults to **10%**. Run **Prefetch status → Test connections** after changing backends.
