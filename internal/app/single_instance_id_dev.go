// SPDX-License-Identifier: GPL-3.0-or-later

//go:build dev

package app

// singleInstanceBaseID separates `wails3 dev` builds from an installed
// production Thaw app so local development never collides with the user's
// running instance.
const singleInstanceBaseID = "com.technarion.thaw.dev"
