module github.com/gsid-nl/misiv-admin

go 1.26.0

require (
	golang.org/x/crypto v0.62.0
	golang.org/x/term v0.49.0
)

require golang.org/x/sys v0.51.0 // indirect

// The packages of the page are no part of the program.
ignore ./web/node_modules
