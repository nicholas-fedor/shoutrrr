// Package watchgoose sends heartbeat pings to Watchgoose, a monitor for cron
// jobs, backups, and other scheduled work.
//
// Upstream documentation: https://watchgoose.com/docs/http_api/
//
// # URL Format
//
//	watchgoose://CHECK_UUID[?state=STATE][&rid=RUN_ID][&title=TITLE]
//	watchgoose://PING_KEY/SLUG[?state=STATE][&create=Yes][&rid=RUN_ID][&title=TITLE]
//
// The first form names a check by its UUID. The second names it by the
// project's ping key and the check's slug.
//
// # Query Parameters
//
//   - state: the signal the ping sends, one of success, start, fail, or log, or
//     an exit status from 0 to 255. Success when left out.
//   - create: creates the check on its first ping. Ping key URLs only.
//   - rid: a run ID, a UUID that pairs a start ping with the ping that ends the
//     run.
//   - title: a title, sent as the first line of the ping's log.
//
// Each key is also a send param. One URL can then send the start ping and the
// result of a job.
//
// # Message
//
// The message is the body of the ping, which Watchgoose keeps as the ping's
// log. Watchgoose stores the first 10000 bytes.
//
// # Message Level
//
// A message at the Error level sends a fail ping while neither the URL nor the
// send params set state.
//
// # Example
//
//	watchgoose://5bf66975-d4c7-4bf5-bcc8-b8d8a82ea278
//	watchgoose://PING_KEY/database-backup?create=Yes
package watchgoose
