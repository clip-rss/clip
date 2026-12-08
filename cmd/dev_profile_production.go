//go:build production

package main

// Production packages replace the legacy app, so they open the shared data
// directory unless the user names an isolated one for a drill.
const productionDataDirectoryAllowed = true

// Production launches ignore the development profile environment.
func nativeDevDataDirectory(argument string) string { return argument }
