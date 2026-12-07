---
summary: Find and fix failing indexers when searches return nothing
---

1. `query prowlarr indexers` lists every indexer. Look for `enabled: false` and `failing_until`: Prowlarr pauses an indexer after failures and retries it later.
2. `query prowlarr test` tests every enabled indexer and reports the ones that fail with their error. Pass `"ids": [<id>]` to test disabled ones too.
3. `query prowlarr stats` shows failed queries and response times per indexer. An indexer with many failures or very slow responses slows down every search.
4. Fixes the agent can do, after asking the user:
   - Disable a broken indexer so it stops slowing searches: `do prowlarr enable {"id": <id>, "enabled": false}`.
   - Re-enable one that works again: `do prowlarr enable {"id": <id>, "enabled": true}`.
   - Push the indexer list to Radarr, Sonarr and Lidarr right away: `do prowlarr sync`. `query prowlarr applications` shows the connected apps.
5. Errors like expired cookies, a bad API key, or a site behind Cloudflare need the user to fix the indexer settings in the Prowlarr UI. Report the error as it is.
