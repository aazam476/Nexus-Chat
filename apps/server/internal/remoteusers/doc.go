// Package remoteusers keeps the accounts of other instances' users who
// take part in this instance's servers (ADR 0019). Such an account is a
// user row with home_domain set and the username name@domain; it never
// signs in. Its profile comes from its home instance and is refreshed
// daily, and its published identity and key packages are always fetched
// from there, so the home instance stays the authority on its users' keys.
package remoteusers
