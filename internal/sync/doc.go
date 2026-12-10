// Package sync implements note push/pull against notes + note_changes.
//
// Pull cursor is note_changes.seq. Push should reject/skip when
// incoming.version is not greater than notes.version, and append one
// note_changes row per accepted version (UNIQUE note_id+version).
package sync
