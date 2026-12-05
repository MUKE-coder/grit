package scaffold

// SessionCookieName is the marker cookie a project's frontend writes to say
// "this browser has signed in here". The edge gate reads it before any
// JavaScript runs, to decide whether to serve the app or the login page.
//
// Scoped to the project, because cookies ignore the port. A marker written by
// a project on localhost:3000 is sent to localhost:3001 and every other port
// on that host, so without the project in the name the last project you ran
// decided whether the next one believed you were signed in. That produced two
// symptoms that look nothing like a cookie problem: a signed-out stranger
// served the app's shell, and a signed-in reader bounced to the login page by
// a project they had never opened.
//
// surface is "web" or "admin". One browser can hold a session in both halves
// of a project and they stay independent, which is the whole reason these
// markers exist rather than the API's own cookie being read.
//
// Anything that needs this name must call this function. The gate that reads
// the cookie and the code that writes it are a pair that has to agree, and a
// second copy of the string is how such a pair stops agreeing: each file
// reads correctly on its own, and nobody can sign in.
func SessionCookieName(project, surface string) string {
	return "grit_" + storageScope(project) + "_" + surface + "_session"
}
