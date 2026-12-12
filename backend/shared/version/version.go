// Package version says which version this software is.
//
// **It is a hand-written constant, not the build date**: a date changes on every
// build without saying anything new, and two installations with the same code would say different things.
// What needs to be known —which version is installed— is said by the number.
//
// **It changes when a version is closed**, in the same work in which the repository is tagged: the
// application version and the database schema version are the same thing. Version 1.4 changes the
// ticket permission matrix and adds the `assigned` ticket state in `backend/migrations/v1.4.sql`.
//
// The format is **FEATURE.PATCH**: the first number identifies a feature and the second a
// patch. It lives in `shared` because the module that publishes the brand reads it and anyone can read it.
package version

// Version is the version of this installation, without the `v`: the interface adds the `v` when showing it
// (docs/modules/settings.md, section 5.9).
const Version = "1.4"

// Development distinguishes the still-open tree from a published, tagged version. When a
// version is closed it turns false in the same change that creates the tag and updates SourceURL.
const Development = true

// License is the SPDX identifier of the license applicable to this tree.
const License = "AGPL-3.0-only"

// SourceURL identifies the corresponding source code. During development it points to the repository;
// a published version must point to the exact tag for Version.
const SourceURL = "https://github.com/Catalina-Support/catalina-support"
