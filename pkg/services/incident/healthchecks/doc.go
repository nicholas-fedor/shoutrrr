// Package healthchecks sends heartbeat pings to Healthchecks, a monitor for
// cron jobs, backups, and other scheduled work. It pings a check on
// Healthchecks.io or on a self-hosted Healthchecks server.
//
// Upstream documentation: https://healthchecks.io/docs/http_api/
//
// # URL Format
//
//	healthchecks://HOST[:PORT][/BASE_PATH]/CHECK_UUID[?state=STATE][&rid=RUN_ID][&title=TITLE]
//	healthchecks://HOST[:PORT][/BASE_PATH]/PING_KEY/SLUG[?state=STATE][&create=Yes][&rid=RUN_ID][&title=TITLE]
//
// The service URL is the check's ping URL with healthchecks as its scheme. The
// first form names a check by its UUID. The second names it by the project's
// ping key and the check's slug. A self-hosted server has a base path before
// them, which is /ping unless the server sets another.
//
// A path that ends with a UUID is read as the first form. Any other path is
// read as ending with a ping key and a slug.
//
// # Query Parameters
//
//   - state: the signal the ping sends, one of success, start, fail, or log, or
//     an exit status from 0 to 255. Success when left out.
//   - create: creates the check on its first ping. Ping key URLs only.
//   - rid: a run ID, a UUID that pairs a start ping with the ping that ends the
//     run.
//   - title: a title, sent as the first line of the ping's log.
//   - disabletls: sends over HTTP instead of HTTPS.
//   - skiptlsverify: skips verification of the server's TLS certificate.
//
// Each key is also a send param. One URL can then send the start ping and the
// result of a job.
//
// # Message
//
// The message is the body of the ping, which Healthchecks keeps as the ping's
// log. Healthchecks.io stores the first 100 kB. A self-hosted server stores
// the first 10000 bytes unless it sets another limit.
//
// # Message Level
//
// A message at the Error level sends a fail ping while neither the URL nor the
// send params set state.
//
// # Replies
//
// Healthchecks replies "OK" to a ping it records and "Created" when that ping
// also creates its check. A send succeeds only on these two replies.
//
// Healthchecks.io answers a ping for a check UUID it does not know, or one
// over its rate limit, with a success status. Its reply names the reason, as
// in "OK (not found)". A send fails on such a reply with [ErrPingIgnored].
//
// Any other success reply, such as the sign-in page of a proxy in front of the
// server, fails the send with [ErrPingUnconfirmed]. One that ends before it can
// be read fails the send with the read error.
//
// # Example
//
//	healthchecks://hc-ping.com/5bf66975-d4c7-4bf5-bcc8-b8d8a82ea278
//	healthchecks://hc-ping.com/PING_KEY/database-backup?create=Yes
//	healthchecks://hc.example.com/ping/5bf66975-d4c7-4bf5-bcc8-b8d8a82ea278
package healthchecks
