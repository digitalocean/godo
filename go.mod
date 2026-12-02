module github.com/digitalocean/godo

go 1.23.0

// Contains retagging issue
retract (
	v1.165.0
	v1.164.0
)

require (
	github.com/google/go-querystring v1.1.0
	github.com/hashicorp/go-retryablehttp v0.7.7
	github.com/stretchr/testify v1.8.4
	golang.org/x/oauth2 v0.27.0
	golang.org/x/term v0.24.0
	golang.org/x/time v0.6.0
)

require (
	github.com/davecgh/go-spew v1.1.1 // indirect
	github.com/hashicorp/go-cleanhttp v0.5.2 // indirect
	github.com/pmezard/go-difflib v1.0.0 // indirect
	golang.org/x/sys v0.25.0 // indirect
	gopkg.in/yaml.v3 v3.0.1 // indirect
)
