# Optional Google Meet metadata access

Enable the Google Meet REST API in the same Google Cloud project as the existing Calendar OAuth client. The API has [no additional usage charge](https://developers.google.com/workspace/meet/api/guides/limits). Review the [sensitive read scope](https://developers.google.com/workspace/meet/api/guides/authenticate-authorize) and your OAuth audience before rollout.

Set `GOOGLE_MEET_READ_UPGRADE=1` on an HTTPS instance. As the signed-in workspace owner, open `/v1/calendar/google-meet` and select the Google account matching your owner email. The connected Google destination must already use this address as its calendar ID and check conflicts. The existing `/v1/calendar/callback` redirect URI is reused. No additional client or callback URI is required.

The grant retains Calendar access and adds `meetings.space.readonly` for metadata on accessible meetings, including participant records. This can cover meetings beyond the ones booked here. The grant does not admit a bot, start recording, or give permission from guests. Ordinary sign-ins and new calendar connections request their usual scopes.

Only a browser session can start and complete the upgrade. Complete it in the same browser within ten minutes. Calnode verifies the scopes after refreshing and checks the primary calendar identity before updating the matching connection in place. If verification fails, the stored credentials remain unchanged. After success, check the downstream reader before use. A subsequent regular reconnection may drop the extra scope.

Removing the setting disables the upgrade route. To revoke access, remove the grant in Google Account settings. Revocation can also interrupt Calendar access, so reconnect Calendar and check booking availability afterward. Do not retain OAuth callback query strings in access logs.
